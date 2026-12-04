package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"eventstorm/apps/fleet-api/internal/application"
	"eventstorm/apps/fleet-api/internal/domain"
	"eventstorm/apps/fleet-api/internal/infrastructure/postgres/db"
	"eventstorm/contracts"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, queries: db.New(pool)}
}

func (s *Store) RegisterVehicle(ctx context.Context, id string) error {
	return mapError(s.queries.RegisterVehicle(ctx, id))
}

func (s *Store) CreateDelivery(ctx context.Context, delivery application.Delivery) error {
	params := db.CreateDeliveryParams{
		ID: dbID(delivery.ID), Latitude: delivery.Destination.Latitude, Longitude: delivery.Destination.Longitude,
	}
	if delivery.Pickup != nil {
		params.PickupLatitude = pgtype.Float8{Float64: delivery.Pickup.Latitude, Valid: true}
		params.PickupLongitude = pgtype.Float8{Float64: delivery.Pickup.Longitude, Valid: true}
	}
	return s.queries.CreateDelivery(ctx, params)
}

func (s *Store) GetDelivery(ctx context.Context, id string) (application.Delivery, error) {
	row, err := s.queries.GetDelivery(ctx, dbID(id))
	if err != nil {
		return application.Delivery{}, mapError(err)
	}

	delivery := application.Delivery{
		ID: id, State: domain.DeliveryState(row.State),
		Destination: contracts.Position{Latitude: row.Latitude, Longitude: row.Longitude},
	}
	if row.PickupLatitude.Valid {
		delivery.Pickup = &contracts.Position{Latitude: row.PickupLatitude.Float64, Longitude: row.PickupLongitude.Float64}
	}
	if row.CurrentAssignmentID.Valid {
		delivery.Assignment = &application.Assignment{
			ID: row.CurrentAssignmentID.String(), VehicleID: row.VehicleID.String,
			CommandID: row.CommandID.String(), PublicationStatus: row.PublicationStatus,
			ExecutionStatus: domain.ExecutionStatus(row.ExecutionStatus.String),
			FailureReason:   row.FailureReason.String, CommandExpiresAt: row.CommandExpiresAt.Time.UTC(),
		}
	}
	return delivery, nil
}

func (s *Store) Assign(ctx context.Context, deliveryID, vehicleID string, makeCommand func(application.Delivery) contracts.Command) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		delivery, err := q.LockDelivery(ctx, dbID(deliveryID))
		if err != nil {
			return mapError(err)
		}
		state := domain.DeliveryState(delivery.State)
		if err := state.CanAssign(); err != nil {
			return err
		}
		if _, err := q.LockVehicle(ctx, vehicleID); err != nil {
			return mapError(err)
		}

		route := application.Delivery{
			ID: deliveryID, State: state,
			Destination: contracts.Position{Latitude: delivery.Latitude, Longitude: delivery.Longitude},
		}
		if delivery.PickupLatitude.Valid {
			route.Pickup = &contracts.Position{Latitude: delivery.PickupLatitude.Float64, Longitude: delivery.PickupLongitude.Float64}
		}
		command := makeCommand(route)
		payload, err := json.Marshal(command)
		if err != nil {
			return err
		}
		assignmentID := dbID(command.Payload.AssignmentID)
		if err := q.CreateAssignment(ctx, db.CreateAssignmentParams{
			ID: assignmentID, DeliveryID: delivery.ID, VehicleID: vehicleID,
		}); err != nil {
			return mapError(err)
		}
		if err := q.SetAssigned(ctx, db.SetAssignedParams{
			ID: delivery.ID, CurrentAssignmentID: assignmentID,
		}); err != nil {
			return err
		}
		return q.EnqueueCommand(ctx, db.EnqueueCommandParams{
			ID: dbID(command.ID), AssignmentID: assignmentID, VehicleID: vehicleID,
			Payload: payload, ExpiresAt: pgtype.Timestamptz{Time: command.ExpiresAt, Valid: true},
		})
	})
}

func (s *Store) ApplyResult(ctx context.Context, result contracts.Result) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		target, err := q.FindCommandAssignment(ctx, db.FindCommandAssignmentParams{
			ID: dbID(result.CommandID), VehicleID: result.VehicleID,
		})
		if err != nil {
			return mapError(err)
		}

		// Use the same delivery-first lock order as assignment creation.
		delivery, err := q.LockDelivery(ctx, target.DeliveryID)
		if err != nil {
			return err
		}
		if delivery.CurrentAssignmentID != target.ID {
			return nil
		}
		assignment, err := q.LockAssignment(ctx, target.ID)
		if err != nil || !assignment.Active {
			return err
		}

		next, active, changed := domain.DeliveryState(delivery.State).ApplyResult(
			domain.ExecutionStatus(assignment.ExecutionStatus.String), domain.ExecutionStatus(result.Status),
		)
		if !changed {
			return nil
		}
		if err := q.SetExecutionResult(ctx, db.SetExecutionResultParams{
			ID: assignment.ID, Active: active,
			ExecutionStatus: pgtype.Text{String: result.Status, Valid: true},
			FailureReason:   pgtype.Text{String: result.FailureReason, Valid: result.FailureReason != ""},
		}); err != nil {
			return err
		}
		return q.SetDeliveryState(ctx, db.SetDeliveryStateParams{ID: delivery.ID, State: string(next)})
	})
}

func (s *Store) DispatchOne(ctx context.Context, publish func(context.Context, string, []byte) error) (bool, error) {
	var publishErr error
	claimed := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		command, err := q.ClaimCommand(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		claimed = true

		deadline := time.Now().Add(3 * time.Second)
		if command.ExpiresAt.Time.Before(deadline) {
			deadline = command.ExpiresAt.Time
		}
		attempt, cancel := context.WithDeadline(ctx, deadline)
		publishErr = publish(attempt, command.VehicleID, command.Payload)
		cancel()
		if publishErr == nil {
			return q.RecordPublished(ctx, command.ID)
		}

		delay := time.Second << min(command.Attempts, 5)
		return q.ScheduleRetry(ctx, db.ScheduleRetryParams{
			ID: command.ID, NextAttemptAt: pgtype.Timestamptz{Time: time.Now().Add(delay), Valid: true},
		})
	})
	if err != nil {
		return claimed, err
	}
	if publishErr != nil {
		return claimed, fmt.Errorf("publish command, retry scheduled: %w", publishErr)
	}
	return claimed, nil
}

// IDs are generated by the service or validated at the transport boundary.
func dbID(id string) pgtype.UUID {
	return pgtype.UUID{Bytes: uuid.MustParse(id), Valid: true}
}

func mapError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrConflict
	}
	return err
}

func (s *Store) RecordVehicleEvent(ctx context.Context, event contracts.VehicleEvent, payload []byte) error {
	return s.queries.RecordVehicleEvent(ctx, db.RecordVehicleEventParams{
		EventID: dbID(event.EventID), VehicleID: event.VehicleID, EventType: event.Type,
		ObservedAt: pgtype.Timestamptz{Time: event.Timestamp, Valid: true}, Payload: payload,
	})
}

func (s *Store) ConsoleSnapshot(ctx context.Context) ([]byte, error) {
	return s.queries.ConsoleSnapshot(ctx)
}
