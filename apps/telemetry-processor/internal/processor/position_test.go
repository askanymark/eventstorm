package processor

import (
	"testing"
	"time"

	"eventstorm/contracts"
)

func TestPositionOrdering(t *testing.T) {
	now := time.Now()
	previous := contracts.Telemetry{EventID: "previous", Sequence: 9, Timestamp: now}
	tests := []struct {
		name      string
		timestamp time.Time
		sequence  uint64
		want      bool
	}{
		{"older timestamp", now.Add(-time.Nanosecond), 10, false},
		{"same timestamp lower sequence", now, 8, false},
		{"same timestamp same sequence", now, 9, false},
		{"same timestamp higher sequence", now, 10, true},
		{"newer timestamp after simulator restart", now.Add(time.Nanosecond), 1, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := advances(contracts.Telemetry{Timestamp: tc.timestamp, Sequence: tc.sequence}, previous); got != tc.want {
				t.Errorf("advances = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestBatteryTransitions(t *testing.T) {
	low := contracts.Telemetry{EventID: "low", BatteryPercent: 19}
	healthy := contracts.Telemetry{EventID: "healthy", BatteryPercent: 20}
	first := batteryChange(low, contracts.Telemetry{})
	if first == nil || first.Type != contracts.BatteryLow || first.SourceEventID != low.EventID {
		t.Fatalf("first low reading: %+v", first)
	}
	if duplicate := batteryChange(low, healthy); duplicate == nil || duplicate.EventID != first.EventID {
		t.Fatalf("event ID changed during replay: %+v", duplicate)
	}
	if recovered := batteryChange(healthy, low); recovered == nil || recovered.Type != contracts.BatteryRecovered || recovered.EventID == first.EventID {
		t.Fatalf("recovery: %+v", recovered)
	}
	if batteryChange(low, low) != nil || batteryChange(healthy, contracts.Telemetry{}) != nil {
		t.Fatal("non-transitions emitted events")
	}
}
