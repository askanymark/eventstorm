package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"eventstorm/contracts"
	"eventstorm/internal/mqttbus"
	"eventstorm/internal/runtimeconfig"
	"eventstorm/internal/stream"

	"golang.org/x/sync/errgroup"
)

func main() {
	logger := runtimeconfig.Logger()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("MQTT ingestor stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	producer, err := stream.Client(runtimeconfig.String("KAFKA_BROKERS", "127.0.0.1:19092"))
	if err != nil {
		return err
	}
	defer producer.Close()

	bus := &mqttbus.Client{
		Broker:       runtimeconfig.String("MQTT_URL", "tcp://127.0.0.1:1883"),
		ID:           runtimeconfig.String("MQTT_CLIENT_ID", "eventstorm-telemetry-ingestor"),
		Subscription: contracts.Topic("+", "telemetry"), Logger: logger,
	}
	var forwarded, invalid, failures atomic.Uint64
	mux := runtimeconfig.Probes(func(ctx context.Context) error {
		if !bus.Ready() {
			return mqttbus.ErrDisconnected
		}
		return producer.Ping(ctx)
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(w, "# TYPE eventstorm_ingest_forwarded_total counter\neventstorm_ingest_forwarded_total %d\n"+
			"# TYPE eventstorm_ingest_invalid_total counter\neventstorm_ingest_invalid_total %d\n"+
			"# TYPE eventstorm_ingest_publish_failures_total counter\neventstorm_ingest_publish_failures_total %d\n",
			forwarded.Load(), invalid.Load(), failures.Load())
	})
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error {
		bus.Run(ctx, func(ctx context.Context, topic string, payload []byte) error {
			vehicle, validTopic := contracts.TelemetryVehicle(topic)
			message, validation := contracts.DecodeTelemetry(payload)
			if !validTopic || validation != nil || vehicle != message.VehicleID {
				reason := "vehicle ID does not match MQTT topic"
				if validation != nil {
					reason = validation.Error()
				}
				err := stream.DeadLetter(ctx, producer, contracts.DeadLetter{
					Source: "mqtt", Topic: topic, VehicleID: vehicle, Reason: reason,
				}, payload)
				if err == nil {
					invalid.Add(1)
				} else {
					failures.Add(1)
				}
				return err
			}
			err := stream.Publish(ctx, producer, contracts.RawTelemetryTopic, vehicle, payload)
			if err == nil {
				forwarded.Add(1)
			} else {
				failures.Add(1)
			}
			return err
		})
		return nil
	})
	group.Go(func() error { return runtimeconfig.Serve(ctx, runtimeconfig.String("HTTP_ADDR", ":8082"), mux) })
	return group.Wait()
}
