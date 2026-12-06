package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"eventstorm/apps/fleet-api/internal/application"
	"eventstorm/apps/fleet-api/internal/domain"
	"eventstorm/contracts"
)

type API struct {
	Access   *Access
	Snapshot func(context.Context) ([]byte, error)
	Events   *EventStream
	Fleet    application.Fleet
	Ready    func(context.Context) error
	Logger   *slog.Logger
}

func (api API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /console", api.Access.require(demo, api.console))
	mux.HandleFunc("POST /vehicles", api.Access.require(simulationOperator, api.register))
	mux.HandleFunc("POST /deliveries", api.Access.require(operator, api.create))
	mux.HandleFunc("POST /deliveries/{deliveryId}/assignments", api.Access.require(operator, api.assign))
	mux.HandleFunc("GET /deliveries/{deliveryId}", api.Access.require(demo, api.get))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if err := api.Ready(ctx); err != nil {
			reply(w, http.StatusServiceUnavailable, map[string]string{"error": "service is unavailable"})
			return
		}
		reply(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	outer := http.NewServeMux()
	outer.HandleFunc("GET /events", api.Access.stream(api.Events.ServeHTTP))
	outer.HandleFunc("GET /metrics", api.Events.Metrics)
	outer.Handle("/", http.TimeoutHandler(mux, 5*time.Second, "{\"error\":\"request timed out\"}\n"))
	return outer
}

func (api API) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID string `json:"id"`
	}
	if !read(w, r, &input) {
		return
	}
	if err := api.Fleet.RegisterVehicle(r.Context(), input.ID); err != nil {
		api.fail(w, r, err)
		return
	}
	api.Events.Notify()
	reply(w, http.StatusCreated, input)
}

func (api API) create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Destination *contracts.Position `json:"destination"`
		Pickup      *contracts.Position `json:"pickup"`
	}
	if !read(w, r, &input) {
		return
	}
	delivery, err := api.Fleet.CreateDelivery(r.Context(), input.Destination, input.Pickup)
	if err != nil {
		api.fail(w, r, err)
		return
	}
	api.Events.Notify()
	w.Header().Set("Location", "/deliveries/"+delivery.ID)
	reply(w, http.StatusCreated, delivery)
}

func (api API) assign(w http.ResponseWriter, r *http.Request) {
	var input struct {
		VehicleID string `json:"vehicle_id"`
	}
	if !read(w, r, &input) {
		return
	}
	assignment, err := api.Fleet.Assign(r.Context(), r.PathValue("deliveryId"), input.VehicleID)
	if err != nil {
		api.fail(w, r, err)
		return
	}
	api.Events.Notify()
	reply(w, http.StatusCreated, assignment)
}

func (api API) get(w http.ResponseWriter, r *http.Request) {
	delivery, err := api.Fleet.GetDelivery(r.Context(), r.PathValue("deliveryId"))
	if err != nil {
		api.fail(w, r, err)
		return
	}
	reply(w, http.StatusOK, delivery)
}

func read(w http.ResponseWriter, r *http.Request, target any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if err == nil {
		err = contracts.Decode(data, target)
	}
	if err != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON request body"})
		return false
	}
	return true
}

func (api API) fail(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	message := "internal server error"
	switch {
	case errors.Is(err, domain.ErrInvalid):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrNotFound):
		status, message = http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrConflict):
		status, message = http.StatusConflict, err.Error()
	default:
		api.Logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	reply(w, status, map[string]string{"error": message})
}

func reply(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (api API) console(w http.ResponseWriter, r *http.Request) {
	data, err := api.Snapshot(r.Context())
	if err != nil {
		api.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}
