package migrations

import (
	"time"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// measurements202611250001 is the measurements table as this migration creates
// it. Frozen: later schema changes get new migrations, never edits here.
type measurements202611250001 struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement"`
	Device     string    `gorm:"not null;index:idx_measurements_latest,priority:1"`
	Quantity   string    `gorm:"not null;index:idx_measurements_latest,priority:2"`
	Value      float64   `gorm:"not null;precision:6;scale:1"` // tenths, as Devices report them
	MeasuredAt time.Time `gorm:"not null;index:idx_measurements_latest,priority:3,sort:desc"`
}

func (measurements202611250001) TableName() string { return "measurements" }

// createMeasurements adds the measurements table, one row per Measurement,
// indexed for "newest per Device and Quantity".
func createMeasurements() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202611250001_create_measurements",
		Migrate: func(tx *gorm.DB) error {
			return tx.Migrator().CreateTable(&measurements202611250001{})
		},
		Rollback: func(tx *gorm.DB) error {
			return tx.Migrator().DropTable(&measurements202611250001{})
		},
	}
}
