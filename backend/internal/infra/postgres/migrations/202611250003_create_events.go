package migrations

import (
	"time"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// events202611250003 is the events table as this migration creates it.
// Frozen: later schema changes get new migrations, never edits here.
type events202611250003 struct {
	ID      int64          `gorm:"primaryKey;autoIncrement"`
	At      time.Time      `gorm:"not null;index:idx_events_at,sort:desc"`
	Type    string         `gorm:"not null"`
	Actor   string         `gorm:"not null"`
	Device  string         `gorm:"not null"`
	Details datatypes.JSON `gorm:"not null"` // jsonb; its shape depends on Type
}

func (events202611250003) TableName() string { return "events" }

// createEvents adds the Event log: one row per Event, kept forever, indexed
// for "newest first".
func createEvents() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202611250003_create_events",
		Migrate: func(tx *gorm.DB) error {
			return tx.Migrator().CreateTable(&events202611250003{})
		},
		Rollback: func(tx *gorm.DB) error {
			return tx.Migrator().DropTable(&events202611250003{})
		},
	}
}
