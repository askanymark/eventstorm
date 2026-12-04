// Package contracts defines the version 1 MQTT wire messages shared by the applications.
package contracts

import (
	"errors"
	"math"
	"regexp"
	"time"

	"github.com/google/uuid"
)

const (
	Version        = 1
	AssignDelivery = "ASSIGN_DELIVERY"

	Accepted  = "ACCEPTED"
	Rejected  = "REJECTED"
	Executing = "EXECUTING"
	Completed = "COMPLETED"
	Failed    = "FAILED"
)

var vehicleIDPattern = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$")

func ValidVehicleID(id string) bool { return vehicleIDPattern.MatchString(id) }

func Topic(vehicleID, channel string) string {
	return "fleet/vehicles/" + vehicleID + "/" + channel
}

func ValidID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed != uuid.Nil && parsed.String() == id
}

type Position struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (p Position) Valid() bool {
	return math.Abs(p.Latitude) <= 90 && math.Abs(p.Longitude) <= 180
}

const (
	RoutePickup      = "PICKUP"
	RouteDestination = "DESTINATION"
)

type AssignmentPayload struct {
	Pickup       *Position `json:"pickup,omitempty"`
	AssignmentID string    `json:"assignment_id"`
	DeliveryID   string    `json:"delivery_id"`
	Destination  *Position `json:"destination"`
}

type Command struct {
	ID            string            `json:"command_id"`
	Version       int               `json:"schema_version"`
	VehicleID     string            `json:"vehicle_id"`
	Type          string            `json:"type"`
	Payload       AssignmentPayload `json:"payload"`
	IssuedAt      time.Time         `json:"issued_at"`
	ExpiresAt     time.Time         `json:"expires_at"`
	CorrelationID string            `json:"correlation_id"`
}

func (c Command) Validate() error {
	if !ValidID(c.ID) || c.Version != Version || !ValidVehicleID(c.VehicleID) ||
		!ValidID(c.CorrelationID) || c.IssuedAt.IsZero() || !c.ExpiresAt.After(c.IssuedAt) {
		return errors.New("invalid command envelope")
	}
	if c.Type != AssignDelivery || !ValidID(c.Payload.AssignmentID) ||
		!ValidID(c.Payload.DeliveryID) || c.Payload.Destination == nil || !c.Payload.Destination.Valid() {
		return errors.New("invalid assignment payload")
	}
	if c.Payload.Pickup != nil && !c.Payload.Pickup.Valid() {
		return errors.New("invalid assignment pickup")
	}
	return nil
}

type Result struct {
	CommandID     string    `json:"command_id"`
	Version       int       `json:"schema_version"`
	VehicleID     string    `json:"vehicle_id"`
	Status        string    `json:"status"`
	Timestamp     time.Time `json:"timestamp"`
	FailureReason string    `json:"failure_reason,omitempty"`
}

func (r Result) Validate() error {
	if !ValidID(r.CommandID) || r.Version != Version || !ValidVehicleID(r.VehicleID) || r.Timestamp.IsZero() {
		return errors.New("invalid command result envelope")
	}
	switch r.Status {
	case Accepted, Executing, Completed:
		if r.FailureReason == "" {
			return nil
		}
	case Rejected, Failed:
		if r.FailureReason != "" && len(r.FailureReason) <= 256 {
			return nil
		}
	}
	return errors.New("invalid command result status or failure reason")
}

type Telemetry struct {
	RouteTarget    string    `json:"route_target,omitempty"`
	EventID        string    `json:"event_id"`
	Version        int       `json:"schema_version"`
	VehicleID      string    `json:"vehicle_id"`
	Sequence       uint64    `json:"sequence"`
	Timestamp      time.Time `json:"timestamp"`
	Latitude       float64   `json:"latitude"`
	Longitude      float64   `json:"longitude"`
	SpeedKPH       float64   `json:"speed_kph"`
	HeadingDegrees float64   `json:"heading_degrees"`
	BatteryPercent float64   `json:"battery_percent"`
	State          string    `json:"state"`
	AssignmentID   string    `json:"assignment_id,omitempty"`
}

// UnmarshalJSON distinguishes missing coordinates from valid zeroes.
func (p *Position) UnmarshalJSON(data []byte) error {
	var fields struct {
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
	}
	if err := Decode(data, &fields); err != nil {
		return err
	}
	if fields.Latitude == nil || fields.Longitude == nil {
		return errors.New("both coordinates are required")
	}
	*p = Position{Latitude: *fields.Latitude, Longitude: *fields.Longitude}
	return nil
}
