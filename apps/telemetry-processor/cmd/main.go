package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"eventstorm/apps/telemetry-processor/internal/processor"
	"eventstorm/contracts"
	"eventstorm/internal/runtimeconfig"
	"eventstorm/internal/stream"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

func main() {
	logger := runtimeconfig.Logger()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("telemetry processor stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	databaseURL := runtimeconfig.String("DATABASE_URL", "")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	brokers := runtimeconfig.String("KAFKA_BROKERS", "127.0.0.1:19092")
	producer, err := stream.Client(brokers)
	if err != nil {
		return err
	}
	defer producer.Close()

	handler := processor.Processor{Pool: pool, Producer: producer}
	mux := runtimeconfig.Probes(func(ctx context.Context) error {
		if err := pool.Ping(ctx); err != nil {
			return err
		}
		return producer.Ping(ctx)
	})
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error {
		return stream.Consume(ctx, brokers, "eventstorm-telemetry-processor-v1", contracts.RawTelemetryTopic, logger, handler.Handle)
	})
	group.Go(func() error { return runtimeconfig.Serve(ctx, runtimeconfig.String("HTTP_ADDR", ":8083"), mux) })
	return group.Wait()
}
