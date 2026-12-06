package transport

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConsoleAccessRoles(t *testing.T) {
	const origin = "https://console.example.com"
	access, err := NewAccess(origin, "demo", "fleet", "simulation")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, user, groups, method, origin string
		required                           accessLevel
		want                               int
	}{
		{"anonymous stream", "", "", "GET", "", demo, 401},
		{"unknown group", "user", "other", "GET", "", demo, 403},
		{"demo reads", "user", "demo", "GET", "", demo, 204},
		{"demo cannot write", "user", "demo", "POST", origin, operator, 403},
		{"operator can assign", "user", "other,fleet", "POST", origin, operator, 204},
		{"operator cannot register", "user", "fleet", "POST", origin, simulationOperator, 403},
		{"simulation operator can register", "user", "simulation", "POST", origin, simulationOperator, 204},
		{"simulation operator can assign", "user", "simulation", "POST", origin, operator, 204},
		{"cross-origin write", "user", "fleet", "POST", "https://other.example.com", operator, 403},
		{"missing origin", "user", "fleet", "POST", "", operator, 403},
		{"group name must match", "user", "fleet-admin", "POST", origin, operator, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := access.require(tc.required, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			r := httptest.NewRequest(tc.method, origin, nil)
			r.Header.Set("X-EventStorm-User", tc.user)
			r.Header.Set("X-EventStorm-Groups", tc.groups)
			r.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			handler(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
		})
	}
}
