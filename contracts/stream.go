package contracts

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	RawTelemetryTopic       = "telemetry.raw.v1"
	ProcessedTelemetryTopic = "telemetry.processed.v1"
	TelemetryDLQTopic       = "telemetry.dlq.v1"
	VehicleEventsTopic      = "vehicle.events.v1"
	BatteryLow              = "VehicleBatteryLow"
	BatteryRecovered        = "VehicleBatteryRecovered"
)

var telemetryFields = []string{
	"event_id", "schema_version", "vehicle_id", "sequence", "timestamp", "latitude", "longitude",
	"speed_kph", "heading_degrees", "battery_percent", "state",
}

func DecodeTelemetry(data []byte) (Telemetry, error) {
	var t Telemetry
	if len(data) > 16<<10 {
		return t, errors.New("telemetry exceeds size limit")
	}
	fields, err := decodeRequired(data, &t, telemetryFields...)
	if err != nil {
		return t, fmt.Errorf("invalid telemetry JSON: %w", err)
	}
	if _, exists := fields["assignment_id"]; exists && !ValidID(t.AssignmentID) {
		return t, errors.New("invalid telemetry assignment ID")
	}
	if _, exists := fields["route_target"]; exists &&
		(t.AssignmentID == "" || (t.RouteTarget != RoutePickup && t.RouteTarget != RouteDestination)) {
		return t, errors.New("invalid telemetry route target")
	}
	if !ValidID(t.EventID) || !ValidVehicleID(t.VehicleID) || t.Version != Version || t.Sequence == 0 || t.Timestamp.IsZero() {
		return t, errors.New("invalid telemetry envelope")
	}
	if !(Position{Latitude: t.Latitude, Longitude: t.Longitude}).Valid() ||
		t.SpeedKPH < 0 || t.HeadingDegrees < 0 || t.HeadingDegrees >= 360 ||
		t.BatteryPercent < 0 || t.BatteryPercent > 100 {
		return t, errors.New("invalid telemetry measurement")
	}
	switch t.State {
	case "IDLE", "ASSIGNED", "EN_ROUTE", "DELIVERING":
		return t, nil
	default:
		return t, errors.New("invalid vehicle state")
	}
}

func TelemetryVehicle(topic string) (string, bool) {
	parts := strings.Split(topic, "/")
	if len(parts) != 4 || parts[0] != "fleet" || parts[1] != "vehicles" || parts[3] != "telemetry" || !ValidVehicleID(parts[2]) {
		return "", false
	}
	return parts[2], true
}

type VehicleEvent struct {
	EventID        string    `json:"event_id"`
	Version        int       `json:"schema_version"`
	VehicleID      string    `json:"vehicle_id"`
	Type           string    `json:"type"`
	SourceEventID  string    `json:"source_event_id"`
	Timestamp      time.Time `json:"timestamp"`
	BatteryPercent float64   `json:"battery_percent"`
}

func DecodeVehicleEvent(data []byte) (VehicleEvent, error) {
	var e VehicleEvent
	if len(data) > 16<<10 {
		return e, errors.New("vehicle event exceeds size limit")
	}
	if _, err := decodeRequired(data, &e, "event_id", "schema_version", "vehicle_id", "type", "source_event_id", "timestamp", "battery_percent"); err != nil {
		return e, err
	}
	if !e.valid() {
		return e, errors.New("invalid derived vehicle event")
	}
	return e, nil
}

func decodeRequired(data []byte, target any, required ...string) (map[string]json.RawMessage, error) {
	if err := Decode(data, target); err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	for _, field := range required {
		if value := fields[field]; len(value) == 0 || string(value) == "null" {
			return nil, fmt.Errorf("missing required field %s", field)
		}
	}
	return fields, nil
}

func (e VehicleEvent) valid() bool {
	return e.Version == Version && ValidID(e.EventID) && ValidID(e.SourceEventID) &&
		ValidVehicleID(e.VehicleID) && !e.Timestamp.IsZero() &&
		(e.Type == BatteryLow || e.Type == BatteryRecovered) && e.BatteryPercent >= 0 && e.BatteryPercent <= 100
}

type DeadLetter struct {
	Version   int    `json:"schema_version"`
	Source    string `json:"source"`
	Topic     string `json:"topic"`
	VehicleID string `json:"vehicle_id,omitempty"`
	Partition *int32 `json:"partition,omitempty"`
	Offset    *int64 `json:"offset,omitempty"`
	Reason    string `json:"reason"`
	Payload   string `json:"payload_base64"`
	Truncated bool   `json:"truncated"`
}
