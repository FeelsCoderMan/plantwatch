package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm/clause"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
)

// Events reads and writes the Event log.
type Events struct {
	db *postgres.DB
}

// NewEvents returns the Event log on db.
func NewEvents(db *postgres.DB) *Events {
	return &Events{db: db}
}

// Append records e and returns it with its ID.
func (ev *Events) Append(ctx context.Context, e audit.Event) (audit.Event, error) {
	row := toEventRow(e)
	if err := session(ctx, ev.db).Create(&row).Error; err != nil {
		return audit.Event{}, fmt.Errorf("append event: %w", err)
	}
	return row.toEvent(), nil
}

// Recent returns up to limit Events, newest first; never nil.
func (ev *Events) Recent(ctx context.Context, limit int) ([]audit.Event, error) {
	var rows []eventRow
	err := session(ctx, ev.db).
		Order(clause.OrderBy{Columns: []clause.OrderByColumn{
			{Column: clause.Column{Name: columnAt}, Desc: true},
			{Column: clause.Column{Name: columnID}, Desc: true},
		}}).
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("recent events: %w", err)
	}
	out := make([]audit.Event, len(rows))
	for i, row := range rows {
		out[i] = row.toEvent()
	}
	return out, nil
}

// eventRow is one row of eventsTable.
type eventRow struct {
	ID      int64
	At      time.Time
	Type    string
	Actor   string
	Device  string
	Details datatypes.JSON
}

func (eventRow) TableName() string { return eventsTable }

func toEventRow(e audit.Event) eventRow {
	return eventRow{ID: e.ID, At: e.At, Type: string(e.Type), Actor: string(e.Actor), Device: string(e.Device), Details: datatypes.JSON(e.Details)}
}

func (r eventRow) toEvent() audit.Event {
	return audit.Event{
		ID: r.ID, At: r.At, Type: audit.Type(r.Type), Actor: audit.Actor(r.Actor),
		Device: device.Device(r.Device), Details: []byte(r.Details),
	}
}
