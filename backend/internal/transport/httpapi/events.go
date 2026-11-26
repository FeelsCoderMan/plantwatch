package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// EventReader reads the Event log, newest first.
type EventReader interface {
	Recent(ctx context.Context, limit int) ([]audit.Event, error)
}

type events struct {
	log    EventReader
	access Access
}

// NewEvents returns the Event log endpoint, reading from log.
func NewEvents(log EventReader, access Access) HandlerGroup {
	return events{log: log, access: access}
}

// RegisterHandler mounts GET /api/events (read:events).
func (e events) RegisterHandler(r gin.IRouter) {
	r.Group("/api/events").GET("", e.access.Require(access.ReadEvents), e.list)
}

// list answers the newest Events, as many as ?limit= asks (default 50).
func (e events) list(c *gin.Context) {
	limit, err := parseLimit(c.Query(fieldLimit))
	if err != nil {
		respondErr(c, err)
		return
	}
	found, err := e.log.Recent(c.Request.Context(), limit)
	if err != nil {
		respondErr(c, err)
		return
	}
	out := make([]eventResponse, len(found))
	for i, ev := range found {
		out[i] = toEventResponse(ev)
	}
	respond(c, http.StatusOK, out, nil)
}

// parseLimit reads ?limit=: absent is the default; otherwise 1–maxEventsLimit.
func parseLimit(raw string) (int, error) {
	if raw == "" {
		return defaultEventsLimit, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || !isEventsLimit(n) {
		return 0, apperror.InvalidIf(&apperror.Problem{Field: fieldLimit, Code: codeInvalidLimit})
	}
	return n, nil
}

// isEventsLimit reports whether n is an allowed listing size.
func isEventsLimit(n int) bool {
	return n >= 1 && n <= maxEventsLimit
}

// eventResponse is one Event as the API shows it.
type eventResponse struct {
	ID      int64           `json:"id"`
	At      time.Time       `json:"at"`
	Type    audit.Type      `json:"type"`
	Actor   audit.Actor     `json:"actor"`
	Device  string          `json:"device"`
	Details json.RawMessage `json:"details"`
}

func toEventResponse(e audit.Event) eventResponse {
	return eventResponse{ID: e.ID, At: e.At.UTC(), Type: e.Type, Actor: e.Actor, Device: string(e.Device), Details: e.Details}
}
