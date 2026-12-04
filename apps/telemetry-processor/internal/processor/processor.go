package processor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"eventstorm/apps/telemetry-processor/internal/processor/db"
	"eventstorm/contracts"
	"eventstorm/internal/stream"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Processor struct {
	Pool     *pgxpool.Pool
	Producer *kgo.Client
}

func (p Processor) Handle(ctx context.Context, record *kgo.Record) error {
	reading, err := contracts.DecodeTelemetry(record.Value)
	key := string(record.Key)
	if err != nil || reading.VehicleID != key {
		reason := "vehicle ID does not match Kafka key"
		if err != nil {
			reason = err.Error()
		}
		if !contracts.ValidVehicleID(key) {
			key = ""
		}
		return stream.DeadLetter(ctx, p.Producer, contracts.DeadLetter{
			Source: "kafka", Topic: record.Topic, VehicleID: key,
			Partition: &record.Partition, Offset: &record.Offset, Reason: reason,
		}, record.Value)
	}

	output, err := p.record(ctx, reading, record)
	if err != nil {
		return err
	}
	if len(output.PositionPayload) > 0 {
		if err := stream.Publish(ctx, p.Producer, contracts.ProcessedTelemetryTopic, key, output.PositionPayload); err != nil {
			return err
		}
	}
	if len(output.DerivedPayload) > 0 {
		return stream.Publish(ctx, p.Producer, contracts.VehicleEventsTopic, key, output.DerivedPayload)
	}
	return nil
}

func (p Processor) record(ctx context.Context, current contracts.Telemetry, record *kgo.Record) (db.RecordedOutputsRow, error) {
	id := pgtype.UUID{Bytes: uuid.MustParse(current.EventID), Valid: true}
	var output db.RecordedOutputsRow
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		source := db.BeginEventParams{
			EventID: id, VehicleID: current.VehicleID, SourcePartition: record.Partition, SourceOffset: record.Offset,
		}
		inserted, err := q.BeginEvent(ctx, source)
		if err != nil {
			return err
		}
		if inserted == 0 {
			output, err = q.RecordedOutputs(ctx, db.RecordedOutputsParams(source))
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			} // Same event at a different offset.
			return err
		}

		if err := q.LockVehicleStream(ctx, current.VehicleID); err != nil {
			return err
		}
		latest, err := q.LatestPosition(ctx, current.VehicleID)
		var previous contracts.Telemetry
		switch {
		case err == nil:
			previous, err = contracts.DecodeTelemetry(latest)
			if err != nil {
				return fmt.Errorf("decode stored position: %w", err)
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		if !advances(current, previous) {
			return nil
		}
		output.PositionPayload = record.Value
		if event := batteryChange(current, previous); event != nil {
			output.DerivedPayload, err = json.Marshal(event)
			if err != nil {
				return err
			}
		}
		if err := q.SaveLatestPosition(ctx, db.SaveLatestPositionParams{VehicleID: current.VehicleID, Payload: output.PositionPayload}); err != nil {
			return err
		}
		return q.SaveOutputs(ctx, db.SaveOutputsParams{
			EventID: id, PositionPayload: output.PositionPayload, DerivedPayload: output.DerivedPayload,
		})
	})
	return output, err
}
