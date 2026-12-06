package transport

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Access struct {
	origin string
	groups [3]string
}

type accessLevel int

const (
	demo accessLevel = iota
	operator
	simulationOperator
)

func NewAccess(origin, demoGroup, operatorGroup, simulationGroup string) (*Access, error) {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || origin != "https://"+parsed.Host {
		return nil, errors.New("console origin must be an HTTPS origin")
	}
	groups := [3]string{demoGroup, operatorGroup, simulationGroup}
	for i, group := range groups {
		if group == "" || strings.TrimSpace(group) != group || strings.ContainsAny(group, ",\r\n") {
			return nil, errors.New("console role groups must be non-empty and cannot contain commas or line breaks")
		}
		for _, prior := range groups[:i] {
			if prior == group {
				return nil, errors.New("console role groups must be distinct")
			}
		}
	}
	return &Access{origin: origin, groups: groups}, nil
}

func (a *Access) require(level accessLevel, handler http.HandlerFunc) http.HandlerFunc {
	if a == nil {
		return handler
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-EventStorm-User") == "" {
			reply(w, http.StatusUnauthorized, map[string]string{"error": "sign-in required"})
			return
		}
		groups := strings.Split(r.Header.Get("X-EventStorm-Groups"), ",")
		for _, group := range groups {
			for _, allowed := range a.groups[level:] {
				if group == allowed {
					if r.Method == http.MethodPost && r.Header.Get("Origin") != a.origin {
						break
					}
					handler(w, r)
					return
				}
			}
		}
		reply(w, http.StatusForbidden, map[string]string{"error": "access denied"})
	}
}

func (a *Access) stream(handler http.HandlerFunc) http.HandlerFunc {
	if a == nil {
		return handler
	}
	return a.require(demo, func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		handler(w, r.WithContext(ctx))
	})
}
