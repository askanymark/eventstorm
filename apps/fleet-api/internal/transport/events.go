package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"eventstorm/contracts"
)

type eventBatch struct {
	sync      bool
	business  bool
	positions []byte
}

type EventStream struct {
	mu        sync.Mutex
	clients   map[chan eventBatch]struct{}
	positions map[string]contracts.Telemetry
	business  bool
	overflow  bool
	done      chan struct{}
	sent      atomic.Uint64
}

func NewEventStream() *EventStream {
	return &EventStream{
		clients: make(map[chan eventBatch]struct{}), positions: make(map[string]contracts.Telemetry),
		done: make(chan struct{}),
	}
}

func (s *EventStream) Notify() {
	s.mu.Lock()
	s.business = true
	s.mu.Unlock()
}

func (s *EventStream) Position(position contracts.Telemetry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if previous, exists := s.positions[position.VehicleID]; exists {
		if position.Timestamp.Before(previous.Timestamp) ||
			(position.Timestamp.Equal(previous.Timestamp) && position.Sequence <= previous.Sequence) {
			return
		}
	} else if len(s.positions) >= 256 {
		s.overflow = true
		return
	}
	s.positions[position.VehicleID] = position
}

func (s *EventStream) Run(ctx context.Context) {
	defer close(s.done)
	tick := time.NewTicker(750 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.broadcast()
		}
	}
}

func (s *EventStream) broadcast() {
	s.mu.Lock()
	batch := eventBatch{business: s.business, sync: s.overflow}
	positions := s.positions
	s.positions = make(map[string]contracts.Telemetry)
	s.business, s.overflow = false, false
	s.mu.Unlock()

	if len(positions) == 0 && !batch.business && !batch.sync {
		return
	}
	if len(positions) > 0 && !batch.sync {
		list := make([]contracts.Telemetry, 0, len(positions))
		for _, position := range positions {
			list = append(list, position)
		}
		var err error
		batch.positions, err = json.Marshal(list)
		if err != nil {
			batch.sync = true
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for client := range s.clients {
		select {
		case client <- batch:
		default:
			// A slow reader only needs one resync signal. Discard its queued batch.
			select {
			case <-client:
			default:
			}
			client <- eventBatch{sync: true}
		}
	}
}

func (s *EventStream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	client := make(chan eventBatch, 1)
	s.mu.Lock()
	if len(s.clients) >= 100 {
		s.mu.Unlock()
		http.Error(w, "Too many realtime clients", http.StatusServiceUnavailable)
		return
	}
	s.clients[client] = struct{}{}
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.clients, client); s.mu.Unlock() }()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	write := func(message string) bool {
		if err := rc.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return false
		}
		if _, err := fmt.Fprint(w, message); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	const syncFrame = "event: sync\ndata: {}\n\n"
	if !write("retry: 2000\n" + syncFrame) {
		return
	}

	// Each heartbeat also requests resynchronization for expiry and missed changes.
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case <-heartbeat.C:
			if !write(syncFrame) {
				return
			}
		case batch := <-client:
			if batch.sync {
				if !write(syncFrame) {
					return
				}
			} else {
				if len(batch.positions) > 0 && !write("event: positions\ndata: "+string(batch.positions)+"\n\n") {
					return
				}
				if batch.business && !write("event: invalidate\ndata: {}\n\n") {
					return
				}
			}
			s.sent.Add(1)
		}
	}
}

func (s *EventStream) Metrics(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	connected := len(s.clients)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# TYPE eventstorm_sse_connections gauge\neventstorm_sse_connections %d\n", connected)
	fmt.Fprintf(w, "# TYPE eventstorm_sse_batches_total counter\neventstorm_sse_batches_total %d\n", s.sent.Load())
}
