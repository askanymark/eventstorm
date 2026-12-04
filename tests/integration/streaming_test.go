//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"eventstorm/contracts"
	"eventstorm/internal/stream"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/redpanda"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestTelemetryRecoveryAndDerivedEvents(t *testing.T) {
	root, err := filepath.Abs("../..")
	require.NoError(t, err)
	binaries := t.TempDir()
	for _, app := range []string{"mqtt-ingestor", "telemetry-processor", "fleet-api"} {
		run(t, root, "go", "build", "-o", filepath.Join(binaries, app), "./apps/"+app+"/cmd")
	}

	database := startPostgres(t)
	migrateDatabase(t, root, database, "up")
	pool, err := pgxpool.New(t.Context(), database)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	mqttURL := startMosquitto(t, root)

	startup, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	broker, err := redpanda.Run(startup, "docker.redpanda.com/redpandadata/redpanda:v26.2.5")
	if broker != nil {
		testcontainers.CleanupContainer(t, broker)
	}
	require.NoError(t, err)
	seed, err := broker.KafkaSeedBroker(startup)
	require.NoError(t, err)

	create := func(topics ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		command := append([]string{"rpk", "topic", "create", "-p", "1", "-r", "1"}, topics...)
		code, out, err := broker.Exec(ctx, command)
		require.NoError(t, err)
		text, err := io.ReadAll(out)
		require.NoError(t, err)
		require.Zero(t, code, "%s", text)
	}
	create(contracts.VehicleEventsTopic, contracts.TelemetryDLQTopic)

	kafka, err := stream.Client(seed)
	require.NoError(t, err)
	defer kafka.Close()
	kafkaEnv := "KAFKA_BROKERS=" + seed
	dbEnv := "DATABASE_URL=" + database
	mqttEnv := "MQTT_URL=" + mqttURL
	ingestor, _ := startApp(t, filepath.Join(binaries, "mqtt-ingestor"), "/readyz", mqttEnv, kafkaEnv)
	_, _ = startApp(t, filepath.Join(binaries, "fleet-api"), "/readyz", mqttEnv, kafkaEnv, dbEnv)

	mqttClient := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(mqttURL).SetClientID("streaming-integration").
		SetConnectTimeout(3 * time.Second).SetWriteTimeout(time.Second))
	t.Cleanup(func() { mqttClient.Disconnect(100) })
	awaitToken(t, mqttClient.Connect())
	topic := contracts.Topic(vehicleID, "telemetry")
	awaitToken(t, mqttClient.Publish(topic, 1, false, []byte("{")))

	now := time.Now().UTC()
	low := contracts.Telemetry{
		EventID: uuid.NewString(), Version: contracts.Version, VehicleID: vehicleID,
		Sequence: 2, Timestamp: now, State: "IDLE", BatteryPercent: 10,
	}
	lowPayload, err := json.Marshal(low)
	require.NoError(t, err)
	awaitToken(t, mqttClient.Publish(topic, 1, false, lowPayload))

	require.Eventually(t, func() bool {
		status, data, err := request(ingestor+"/metrics", "")
		return err == nil && status == 200 && !strings.Contains(string(data), "\neventstorm_ingest_publish_failures_total 0\n")
	}, 12*time.Second, 100*time.Millisecond, "ingestor did not report the blocked Redpanda publication")
	create(contracts.RawTelemetryTopic)
	_, stopProcessor := startApp(t, filepath.Join(binaries, "telemetry-processor"), "/readyz", kafkaEnv, dbEnv)
	latestPosition := func() string {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		var id string
		_ = pool.QueryRow(ctx, "SELECT payload->>'event_id' FROM telemetry.latest_vehicle_position WHERE vehicle_id=$1", vehicleID).Scan(&id)
		return id
	}
	require.Eventually(t, func() bool { return latestPosition() == low.EventID }, 20*time.Second, 100*time.Millisecond,
		"unacknowledged MQTT telemetry did not survive the ingestor reconnect")
	stopProcessor()
	create(contracts.ProcessedTelemetryTopic)
	_, _ = startApp(t, filepath.Join(binaries, "telemetry-processor"), "/readyz", kafkaEnv, dbEnv)

	publishRaw := func(data []byte) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		require.NoError(t, stream.Publish(ctx, kafka, contracts.RawTelemetryTopic, vehicleID, data))
	}
	publishRaw(lowPayload)
	stale := low
	stale.EventID, stale.Sequence, stale.Timestamp, stale.BatteryPercent = uuid.NewString(), 1, now.Add(-time.Second), 90
	data, err := json.Marshal(stale)
	require.NoError(t, err)
	publishRaw(data)
	publishRaw([]byte("invalid"))
	recovered := low
	recovered.EventID, recovered.Sequence, recovered.Timestamp, recovered.BatteryPercent = uuid.NewString(), 3, now.Add(time.Second), 85
	data, err = json.Marshal(recovered)
	require.NoError(t, err)
	publishRaw(data)

	positions := readStream(t, seed, contracts.ProcessedTelemetryTopic, func(record *kgo.Record) bool {
		return strings.Contains(string(record.Value), recovered.EventID)
	})
	require.Len(t, positions, 2, "only the low and recovered positions should be emitted")
	for i, expected := range []string{low.EventID, recovered.EventID} {
		position, err := contracts.DecodeTelemetry(positions[i].Value)
		require.NoError(t, err)
		require.Equal(t, expected, position.EventID)
		require.Equal(t, vehicleID, string(positions[i].Key))
	}
	letters := readStream(t, seed, contracts.TelemetryDLQTopic, func(record *kgo.Record) bool {
		return strings.Contains(string(record.Value), `"source":"kafka"`)
	})
	require.Len(t, letters, 2)
	for index, source := range []string{"mqtt", "kafka"} {
		var letter contracts.DeadLetter
		require.NoError(t, json.Unmarshal(letters[index].Value, &letter))
		require.Equal(t, source, letter.Source)
		require.NotEmpty(t, letter.Payload)
		if source == "kafka" {
			require.NotNil(t, letter.Offset)
		}
	}

	require.Equal(t, recovered.EventID, latestPosition())
	require.Eventually(t, func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		var kinds []string
		err := pool.QueryRow(ctx,
			"SELECT array_agg(event_type ORDER BY observed_at) FROM fleet_vehicle_events WHERE vehicle_id=$1", vehicleID).Scan(&kinds)
		return err == nil && strings.Join(kinds, ",") == contracts.BatteryLow+","+contracts.BatteryRecovered
	}, 10*time.Second, 100*time.Millisecond, "fleet did not record the replayed battery transitions")
}

func readStream(t *testing.T, broker, topic string, until func(*kgo.Record) bool) []*kgo.Record {
	t.Helper()
	client, err := stream.Client(broker, kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		topic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var records []*kgo.Record
	for ctx.Err() == nil {
		fetches := client.PollRecords(ctx, 1)
		require.NoError(t, fetches.Err())
		for _, record := range fetches.Records() {
			records = append(records, record)
			if until(record) {
				return records
			}
		}
	}
	t.Fatalf("timed out reading %s", topic)
	return nil
}
