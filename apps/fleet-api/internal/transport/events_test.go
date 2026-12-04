package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eventstorm/contracts"
)

type streamRecorder struct {
	*httptest.ResponseRecorder
	frames chan string
}

func (w streamRecorder) SetWriteDeadline(time.Time) error { return nil }

func (w streamRecorder) Flush() {
	w.frames <- w.Body.String()
	w.Body.Reset()
}

func TestEventStreamSyncAndFanout(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hub := NewEventStream()
	go hub.Run(ctx)

	var clients []streamRecorder
	for range 2 {
		recorder := streamRecorder{httptest.NewRecorder(), make(chan string, 4)}
		go hub.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodGet, "/events", nil))
		if event := readEvent(t, recorder); !strings.Contains(event, "event: sync") {
			t.Fatalf("first frame %q", event)
		}
		if got := recorder.Header().Get("Content-Type"); got != "text/event-stream" {
			t.Fatalf("content type %s", got)
		}
		clients = append(clients, recorder)
	}
	current := time.Now()
	hub.Position(contracts.Telemetry{VehicleID: "vehicle-test", Timestamp: current, Sequence: 2})
	hub.Position(contracts.Telemetry{VehicleID: "vehicle-test", Timestamp: current, Sequence: 1})
	hub.Notify()
	for _, recorder := range clients {
		if event := readEvent(t, recorder); !strings.Contains(event, "event: positions") || !strings.Contains(event, `"sequence":2`) {
			t.Fatalf("positions frame %q", event)
		}
		if event := readEvent(t, recorder); !strings.Contains(event, "event: invalidate") {
			t.Fatalf("update frame %q", event)
		}
	}
}

func readEvent(t *testing.T, recorder streamRecorder) string {
	t.Helper()
	select {
	case frame := <-recorder.frames:
		return frame
	case <-time.After(3 * time.Second):
		t.Fatal("timed out reading SSE frame")
		return ""
	}
}
