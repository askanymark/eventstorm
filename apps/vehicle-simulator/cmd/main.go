package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"eventstorm/apps/vehicle-simulator/internal/engine"
	"eventstorm/contracts"
	"eventstorm/internal/mqttbus"
	"eventstorm/internal/runtimeconfig"

	"golang.org/x/sync/errgroup"
)

func main() {
	logger := runtimeconfig.Logger()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("vehicle simulator stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	id := runtimeconfig.String("VEHICLE_ID", "vehicle-01")
	if !contracts.ValidVehicleID(id) {
		return errors.New("VEHICLE_ID is invalid")
	}
	latitude, err := runtimeconfig.Float("START_LATITUDE", 51.5074)
	if err != nil {
		return err
	}
	longitude, err := runtimeconfig.Float("START_LONGITUDE", -0.1278)
	if err != nil {
		return err
	}
	start := contracts.Position{Latitude: latitude, Longitude: longitude}
	if !start.Valid() {
		return errors.New("starting coordinates are out of range")
	}
	speed, err := runtimeconfig.Float("SPEED_KPH", 90)
	if err != nil {
		return err
	}
	scale, err := runtimeconfig.Float("SIMULATION_TIME_SCALE", 1)
	if err != nil {
		return err
	}
	if speed <= 0 || scale <= 0 {
		return errors.New("speed and simulation time scale must be positive")
	}
	interval, err := runtimeconfig.Duration("TELEMETRY_INTERVAL", time.Second)
	if err != nil {
		return err
	}

	vehicle := engine.New(id, start, speed, scale)
	commandTopic := contracts.Topic(id, "commands")
	bus := &mqttbus.Client{
		Broker: runtimeconfig.String("MQTT_URL", "tcp://127.0.0.1:1883"),
		ID:     "eventstorm-vehicle-" + id, Subscription: commandTopic, Logger: logger,
	}

	var mu sync.Mutex
	// Access both the engine and pending results under mu, without holding it during publication.
	var pending []contracts.Result
	queue := func(result contracts.Result) {
		for _, existing := range pending {
			if existing == result {
				return
			}
		}
		pending = append(pending, result)
		logger.Info("vehicle command result", "command_id", result.CommandID, "vehicle_id", id, "status", result.Status)
	}

	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error {
		bus.Run(ctx, func(_ context.Context, topic string, payload []byte) error {
			var command contracts.Command
			if len(payload) > 16<<10 || contracts.Decode(payload, &command) != nil || command.Validate() != nil ||
				topic != commandTopic || command.VehicleID != id {
				logger.Warn("discarded invalid vehicle command", "topic", topic)
				return nil
			}
			mu.Lock()
			defer mu.Unlock()
			queue(vehicle.Handle(command, time.Now()))
			return nil
		})
		return nil
	})
	group.Go(func() error {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
			}

			mu.Lock()
			telemetry, result := vehicle.Tick(time.Now())
			if result != nil {
				queue(*result)
			}
			queued := len(pending)
			mu.Unlock()

			for range queued {
				mu.Lock()
				result := pending[0]
				mu.Unlock()
				attempt, cancel := context.WithTimeout(ctx, 2*time.Second)
				err := publish(attempt, bus, contracts.Topic(id, "acks"), 1, result)
				cancel()
				if err != nil {
					logger.Warn("vehicle result awaiting publication", "command_id", result.CommandID, "error", err)
					break
				}
				mu.Lock()
				pending = pending[1:]
				mu.Unlock()
			}

			if bus.Ready() {
				attempt, cancel := context.WithTimeout(ctx, time.Second)
				err := publish(attempt, bus, contracts.Topic(id, "telemetry"), 0, telemetry)
				cancel()
				if err != nil {
					logger.Warn("telemetry publish failed", "error", err)
				}
			}
		}
	})
	group.Go(func() error {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
		mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
			if !bus.Ready() {
				http.Error(w, "MQTT session unavailable", http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		return runtimeconfig.Serve(ctx, runtimeconfig.String("HTTP_ADDR", ":8081"), mux)
	})
	return group.Wait()
}

func publish(ctx context.Context, bus *mqttbus.Client, topic string, qos byte, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return bus.Publish(ctx, topic, qos, data)
}
