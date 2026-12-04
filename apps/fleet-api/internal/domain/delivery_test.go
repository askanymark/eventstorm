package domain

import (
	"errors"
	"testing"
)

func TestCanAssign(t *testing.T) {
	for _, state := range []DeliveryState{Pending, Assigned, InProgress, Completed} {
		err := state.CanAssign()
		if state == Pending && err != nil || state != Pending && !errors.Is(err, ErrConflict) {
			t.Errorf("%s.CanAssign() = %v", state, err)
		}
	}
}

func TestApplyResult(t *testing.T) {
	tests := []struct {
		name               string
		state              DeliveryState
		previous, incoming ExecutionStatus
		want               DeliveryState
		active, changed    bool
	}{
		{"acceptance starts delivery", Assigned, "", Accepted, InProgress, true, true},
		{"completion closes assignment", InProgress, Accepted, Succeeded, Completed, false, true},
		{"completion can arrive first", Assigned, "", Succeeded, Completed, false, true},
		{"rejection makes delivery assignable", Assigned, "", Rejected, Pending, false, true},
		{"failure makes delivery assignable", InProgress, Accepted, Failed, Pending, false, true},
		{"duplicate result", InProgress, Accepted, Accepted, InProgress, false, false},
		{"late acceptance", InProgress, Executing, Accepted, InProgress, false, false},
		{"late failure after completion", Completed, Succeeded, Failed, Completed, false, false},
		{"result without assignment", Pending, "", Succeeded, Pending, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			state, active, changed := tc.state.ApplyResult(tc.previous, tc.incoming)
			if state != tc.want || active != tc.active || changed != tc.changed {
				t.Fatalf("got (%s, %t, %t), want (%s, %t, %t)", state, active, changed, tc.want, tc.active, tc.changed)
			}
		})
	}
}
