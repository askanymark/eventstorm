package stream

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"eventstorm/contracts"

	"github.com/twmb/franz-go/pkg/kgo"
)

func Client(brokers string, options ...kgo.Opt) (*kgo.Client, error) {
	seeds := strings.Split(brokers, ",")
	for i := range seeds {
		seeds[i] = strings.TrimSpace(seeds[i])
		if seeds[i] == "" {
			return nil, errors.New("KAFKA_BROKERS contains an empty address")
		}
	}
	return kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(seeds...), kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.RecordDeliveryTimeout(5 * time.Second),
	}, options...)...)
}

func Publish(ctx context.Context, client *kgo.Client, topic, key string, value []byte) error {
	return client.ProduceSync(ctx, &kgo.Record{Topic: topic, Key: []byte(key), Value: value}).FirstErr()
}

var unsafeDetail = regexp.MustCompile("[[:cntrl:]]")

func DeadLetter(ctx context.Context, client *kgo.Client, letter contracts.DeadLetter, payload []byte) error {
	letter.Version = contracts.Version
	letter.Truncated = len(payload) > 16<<10
	letter.Payload = base64.StdEncoding.EncodeToString(payload[:min(len(payload), 16<<10)])
	letter.Reason = unsafeDetail.ReplaceAllString(letter.Reason, " ")
	detail := []rune(letter.Reason)
	letter.Reason = string(detail[:min(len(detail), 256)])
	data, err := json.Marshal(letter)
	if err != nil {
		return err
	}
	return Publish(ctx, client, contracts.TelemetryDLQTopic, letter.VehicleID, data)
}

// Consume commits one record only after its handler succeeds. Recreating a
// failed session resumes from the last committed offset instead of advancing
// the in-memory fetch cursor past a failed record.
func Consume(ctx context.Context, brokers, group, topic string, logger *slog.Logger, handle func(context.Context, *kgo.Record) error) error {
	for ctx.Err() == nil {
		client, err := Client(brokers, kgo.ConsumerGroup(group), kgo.ConsumeTopics(topic),
			kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), kgo.DisableAutoCommit(), kgo.BlockRebalanceOnPoll())
		if err != nil {
			return err
		}
		err = consumeSession(ctx, client, handle)
		client.AllowRebalance()
		client.Close()
		if ctx.Err() != nil {
			return nil
		}
		logger.Warn("Kafka consumer session will retry", "group", group, "topic", topic, "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	return nil
}

func consumeSession(ctx context.Context, client *kgo.Client, handle func(context.Context, *kgo.Record) error) error {
	for ctx.Err() == nil {
		fetches := client.PollRecords(ctx, 1)
		if err := fetches.Err(); err != nil {
			return err
		}
		for _, record := range fetches.Records() {
			attempt, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := handle(attempt, record)
			if err == nil {
				err = client.CommitRecords(attempt, record)
			}
			cancel()
			if err != nil {
				return fmt.Errorf("%s partition %d offset %d: %w", record.Topic, record.Partition, record.Offset, err)
			}
		}
		client.AllowRebalance()
	}
	return ctx.Err()
}
