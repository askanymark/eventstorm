package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"eventstorm/apps/fleet-api/internal/application"
	"eventstorm/apps/fleet-api/internal/domain"
	"eventstorm/apps/fleet-api/internal/infrastructure/postgres"
	"eventstorm/apps/fleet-api/internal/transport"
	"eventstorm/contracts"
	"eventstorm/internal/mqttbus"
	"eventstorm/internal/runtimeconfig"
	"eventstorm/internal/stream"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"
)

func main() {
	logger := runtimeconfig.Logger()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("fleet API stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	ttl, err := runtimeconfig.Duration("COMMAND_TTL", 10*time.Minute)
	if err != nil {
		return err
	}
	databaseURL := runtimeconfig.String("DATABASE_URL", "")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	store := postgres.New(pool)

	bus := &mqttbus.Client{
		Broker:       runtimeconfig.String("MQTT_URL", "tcp://127.0.0.1:1883"),
		ID:           runtimeconfig.String("MQTT_CLIENT_ID", "eventstorm-fleet"),
		Subscription: contracts.Topic("+", "acks"), Logger: logger,
	}
	var access *transport.Access
	if origin, enabled := os.LookupEnv("CONSOLE_PUBLIC_ORIGIN"); enabled {
		access, err = transport.NewAccess(origin, os.Getenv("CONSOLE_DEMO_GROUP"), os.Getenv("CONSOLE_OPERATOR_GROUP"), os.Getenv("CONSOLE_SIMULATION_GROUP"))
		if err != nil {
			return err
		}
	}
	events := transport.NewEventStream()
	api := transport.API{
		Access: access, Events: events, Snapshot: store.ConsoleSnapshot,
		Fleet: application.Fleet{Store: store, CommandTTL: ttl}, Logger: logger,
		Ready: func(ctx context.Context) error {
			if !bus.Ready() {
				return mqttbus.ErrDisconnected
			}
			return pool.Ping(ctx)
		},
	}

	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error { events.Run(ctx); return nil })
	if brokers := runtimeconfig.String("KAFKA_BROKERS", ""); brokers != "" {
		group.Go(func() error {
			return stream.Consume(ctx, brokers, "eventstorm-fleet-console-v1", contracts.ProcessedTelemetryTopic, logger,
				func(_ context.Context, record *kgo.Record) error {
					if position, err := contracts.DecodeTelemetry(record.Value); err == nil && position.VehicleID == string(record.Key) {
						events.Position(position)
					}
					return nil
				})
		})
		group.Go(func() error {
			return stream.Consume(ctx, brokers, "eventstorm-fleet-vehicle-events-v1", contracts.VehicleEventsTopic, logger,
				func(ctx context.Context, record *kgo.Record) error {
					event, err := contracts.DecodeVehicleEvent(record.Value)
					if err != nil || event.VehicleID != string(record.Key) {
						logger.Warn("discarded invalid derived vehicle event", "partition", record.Partition, "offset", record.Offset)
						return nil
					}
					if err := store.RecordVehicleEvent(ctx, event, record.Value); err != nil {
						return err
					}
					events.Notify()
					return nil
				})
		})
	}

	group.Go(func() error {
		bus.Run(ctx, func(ctx context.Context, topic string, data []byte) error {
			var result contracts.Result
			if len(data) > 16<<10 || contracts.Decode(data, &result) != nil || result.Validate() != nil ||
				topic != contracts.Topic(result.VehicleID, "acks") {
				logger.Warn("discarded invalid vehicle result", "topic", topic)
				return nil
			}
			err := store.ApplyResult(ctx, result)
			if errors.Is(err, domain.ErrNotFound) {
				logger.Warn("discarded unmatched vehicle result", "command_id", result.CommandID, "vehicle_id", result.VehicleID)
				return nil
			}
			if err == nil {
				events.Notify()
			}
			return err
		})
		return nil
	})
	group.Go(func() error {
		dispatch(ctx, store, bus, logger, events)
		return nil
	})
	group.Go(func() error {
		return runtimeconfig.Serve(ctx, runtimeconfig.String("HTTP_ADDR", ":8080"), api.Handler())
	})
	return group.Wait()
}

func dispatch(ctx context.Context, store *postgres.Store, bus *mqttbus.Client, logger *slog.Logger, events *transport.EventStream) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for ctx.Err() == nil && bus.Ready() {
			attempt, cancel := context.WithTimeout(ctx, 6*time.Second)
			claimed, err := store.DispatchOne(attempt, func(ctx context.Context, vehicleID string, payload []byte) error {
				return bus.Publish(ctx, contracts.Topic(vehicleID, "commands"), 1, payload)
			})
			cancel()
			if err != nil {
				logger.Warn("outbox dispatch attempt ended", "error", err)
				break
			}
			if !claimed {
				break
			}
			events.Notify()
		}
	}
}
