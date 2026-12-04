//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"eventstorm/contracts"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const vehicleID = "vehicle-01"

var httpClient = &http.Client{Timeout: 2 * time.Second}

type delivery struct {
	ID         string `json:"id"`
	State      string `json:"state"`
	Assignment struct {
		CommandID   string `json:"command_id"`
		Publication string `json:"publication_status"`
		Execution   string `json:"execution_status"`
	} `json:"assignment"`
}

func TestDeliverySurvivesFleetRestart(t *testing.T) {
	root, err := filepath.Abs("../..")
	require.NoError(t, err)
	binaries := t.TempDir()
	for _, name := range []string{"fleet-api", "vehicle-simulator"} {
		run(t, root, "go", "build", "-o", filepath.Join(binaries, name), "./apps/"+name+"/cmd")
	}

	database := startPostgres(t)
	migrate := func(operation ...string) { migrateDatabase(t, root, database, operation...) }
	migrate("up")
	migrate("down", "3")
	migrate("up")
	broker := startMosquitto(t, root)

	fleet, stopFleet := startApp(t, filepath.Join(binaries, "fleet-api"), "/healthz",
		"DATABASE_URL="+database, "MQTT_URL=tcp://127.0.0.1:1",
	)
	requireStatus(t, fleet+"/vehicles", `{"id":"vehicle-01"}`, http.StatusCreated, nil)
	requireStatus(t, fleet+"/vehicles", `{"id":"vehicle-01"}`, http.StatusConflict, nil)
	requireStatus(t, fleet+"/deliveries", `{"destination":{"latitude":51}}`, http.StatusBadRequest, nil)
	first := createDelivery(t, fleet)
	second := createDelivery(t, fleet)

	type attempt struct {
		id     string
		status int
		err    error
	}
	assignments := make(chan attempt, 2)
	for _, id := range []string{first.ID, second.ID} {
		go func() {
			status, _, err := request(fleet+"/deliveries/"+id+"/assignments", `{"vehicle_id":"vehicle-01"}`)
			assignments <- attempt{id: id, status: status, err: err}
		}()
	}
	var winner string
	var statuses []int
	for range 2 {
		result := <-assignments
		require.NoError(t, result.err)
		statuses = append(statuses, result.status)
		if result.status == http.StatusCreated {
			winner = result.id
		}
	}
	require.ElementsMatch(t, []int{http.StatusCreated, http.StatusConflict}, statuses)

	var pending delivery
	requireStatus(t, fleet+"/deliveries/"+winner, "", http.StatusOK, &pending)
	require.Equal(t, "ASSIGNED", pending.State)
	require.Equal(t, "PENDING", pending.Assignment.Publication)
	requireStatus(t, fleet+"/deliveries/"+winner+"/assignments", `{"vehicle_id":"vehicle-01"}`, http.StatusConflict, nil)
	stopFleet()

	_, _ = startApp(t, filepath.Join(binaries, "vehicle-simulator"), "/readyz",
		"MQTT_URL="+broker, "VEHICLE_ID="+vehicleID, "TELEMETRY_INTERVAL=100ms",
	)
	commands := make(chan []byte, 4)
	telemetry := make(chan contracts.Telemetry, 128)
	trace := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(broker).SetClientID("integration-observer").
		SetConnectTimeout(3 * time.Second).SetWriteTimeout(time.Second))
	t.Cleanup(func() { trace.Disconnect(100) })
	awaitToken(t, trace.Connect())
	awaitToken(t, trace.Subscribe(contracts.Topic(vehicleID, "commands"), 1, func(_ mqtt.Client, msg mqtt.Message) {
		select {
		case commands <- bytes.Clone(msg.Payload()):
		default:
		}
	}))
	awaitToken(t, trace.Subscribe(contracts.Topic(vehicleID, "telemetry"), 0, func(_ mqtt.Client, msg mqtt.Message) {
		var position contracts.Telemetry
		if json.Unmarshal(msg.Payload(), &position) == nil {
			select {
			case telemetry <- position:
			default:
			}
		}
	}))

	fleet, _ = startApp(t, filepath.Join(binaries, "fleet-api"), "/readyz",
		"DATABASE_URL="+database, "MQTT_URL="+broker,
	)
	var payload []byte
	select {
	case payload = <-commands:
	case <-time.After(5 * time.Second):
		t.Fatal("outbox did not republish the pending command after restart")
	}
	var command contracts.Command
	require.NoError(t, contracts.Decode(payload, &command))
	require.NoError(t, command.Validate())
	require.Equal(t, pending.Assignment.CommandID, command.ID)
	require.Equal(t, &contracts.Position{Latitude: 51.5069, Longitude: -0.1278}, command.Payload.Pickup)

	require.Eventually(t, func() bool {
		current, ok := getDelivery(fleet, winner)
		return ok && current.State == "IN_PROGRESS" && current.Assignment.Execution == contracts.Accepted
	}, 5*time.Second, 50*time.Millisecond, "acceptance never reached the fleet database")

	awaitToken(t, trace.Publish(contracts.Topic(vehicleID, "commands"), 1, false, payload))
	require.Eventually(t, func() bool {
		current, ok := getDelivery(fleet, winner)
		return ok && current.State == "COMPLETED" && current.Assignment.CommandID == command.ID &&
			current.Assignment.Publication == "PUBLISHED" && current.Assignment.Execution == contracts.Completed
	}, 15*time.Second, 100*time.Millisecond, "completion never reached the fleet database")

	var moved, pickedUp, arrived bool
	for len(telemetry) > 0 {
		position := <-telemetry
		moved = moved || position.RouteTarget == contracts.RoutePickup && position.Latitude < 51.5074
		if position.RouteTarget == contracts.RouteDestination && position.Latitude == 51.5069 {
			pickedUp = true
		}
		arrived = arrived || pickedUp && position.State == "DELIVERING" && position.Latitude == 51.5089
	}
	require.True(t, moved, "missing movement telemetry")
	require.True(t, pickedUp, "missing pickup telemetry")
	require.True(t, arrived, "missing destination telemetry after pickup")
	requireStatus(t, fleet+"/deliveries/"+winner+"/assignments", `{"vehicle_id":"vehicle-01"}`, http.StatusConflict, nil)

	// A completed assignment frees the vehicle for another delivery.
	next := createDelivery(t, fleet)
	requireStatus(t, fleet+"/deliveries/"+next.ID+"/assignments", `{"vehicle_id":"vehicle-01"}`, http.StatusCreated, nil)
}

func startPostgres(t *testing.T) string {
	t.Helper()
	password := uuid.NewString()
	dbEndpoint := containerEndpoint(t, "postgres:17.11-alpine", "5432/tcp",
		testcontainers.WithEnv(map[string]string{
			"POSTGRES_USER": "eventstorm", "POSTGRES_DB": "eventstorm", "POSTGRES_PASSWORD": password,
		}),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)),
	)
	database := (&url.URL{
		Scheme: "postgres", User: url.UserPassword("eventstorm", password),
		Host: dbEndpoint, Path: "/eventstorm", RawQuery: "sslmode=disable",
	}).String()
	return database
}

func migrateDatabase(t *testing.T, root, database string, operation ...string) {
	t.Helper()
	args := []string{"-path", "apps/fleet-api/migrations", "-database", database}
	run(t, root, "migrate", append(args, operation...)...)
}

func startMosquitto(t *testing.T, root string) string {
	t.Helper()

	broker := "tcp://" + containerEndpoint(t, "eclipse-mosquitto:2.0.22", "1883/tcp",
		testcontainers.WithFiles(testcontainers.ContainerFile{
			HostFilePath:      filepath.Join(root, "deploy/compose/mosquitto.conf"),
			ContainerFilePath: "/mosquitto/config/mosquitto.conf", FileMode: 0644,
		}),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("1883/tcp")),
	)

	return broker
}

func containerEndpoint(t *testing.T, image, port string, options ...testcontainers.ContainerCustomizer) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	container, err := testcontainers.Run(ctx, image, append(options, testcontainers.WithExposedPorts(port))...)
	if container != nil {
		testcontainers.CleanupContainer(t, container)
	}
	require.NoError(t, err)
	endpoint, err := container.PortEndpoint(ctx, port, "")
	require.NoError(t, err)
	return endpoint
}

func run(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), name, args...)
	command.Dir = dir
	out, err := command.CombinedOutput()
	require.NoError(t, err, "%s output: %s", name, out)
}

func startApp(t *testing.T, path, probe string, env ...string) (string, func()) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()
	require.NoError(t, listener.Close())

	command := exec.Command(path)
	command.Env = append(os.Environ(), append(env, "HTTP_ADDR="+addr)...)
	log, err := os.CreateTemp(t.TempDir(), "app-*.log")
	require.NoError(t, err)
	command.Stdout, command.Stderr = log, log
	require.NoError(t, command.Start())
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	stop := func() {
		_ = command.Process.Signal(syscall.SIGTERM)
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(8 * time.Second):
			_ = command.Process.Kill()
			<-done
			t.Error("application did not shut down")
		}
	}
	stopOnce := sync.OnceFunc(stop)
	t.Cleanup(func() {
		defer log.Close()
		defer func() {
			if t.Failed() {
				output, _ := os.ReadFile(log.Name())
				t.Logf("%s output:\n%s", filepath.Base(path), output)
			}
		}()
		stopOnce()
	})

	base := "http://" + addr
	require.Eventually(t, func() bool {
		status, _, err := request(base+probe, "")
		return err == nil && (status == http.StatusOK || status == http.StatusNoContent)
	}, 10*time.Second, 50*time.Millisecond)
	return base, stopOnce
}

func awaitToken(t *testing.T, token mqtt.Token) {
	t.Helper()
	require.True(t, token.WaitTimeout(5*time.Second), "MQTT operation timed out")
	require.NoError(t, token.Error())
}

func createDelivery(t *testing.T, fleet string) delivery {
	t.Helper()
	var created delivery
	requireStatus(t, fleet+"/deliveries", `{"pickup":{"latitude":51.5069,"longitude":-0.1278},"destination":{"latitude":51.5089,"longitude":-0.1278}}`, http.StatusCreated, &created)
	require.Equal(t, "PENDING", created.State)
	require.NotEmpty(t, created.ID)
	return created
}

func getDelivery(fleet, id string) (delivery, bool) {
	status, data, err := request(fleet+"/deliveries/"+id, "")
	var current delivery
	ok := err == nil && status == http.StatusOK && json.Unmarshal(data, &current) == nil
	return current, ok
}

func requireStatus(t *testing.T, endpoint, body string, want int, target any) {
	t.Helper()
	status, data, err := request(endpoint, body)
	require.NoError(t, err)
	require.Equal(t, want, status, "%s: %s", endpoint, data)
	if target != nil {
		require.NoError(t, json.Unmarshal(data, target))
	}
}

func request(endpoint, body string) (int, []byte, error) {
	var response *http.Response
	var err error
	if body == "" {
		response, err = httpClient.Get(endpoint)
	} else {
		response, err = httpClient.Post(endpoint, "application/json", bytes.NewBufferString(body))
	}
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	return response.StatusCode, data, err
}
