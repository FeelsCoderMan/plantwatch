package migrations

import (
	"time"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// fanControls202611260001 is the fan_controls table as this migration
// creates it. Frozen: later schema changes get new migrations, never edits here.
type fanControls202611260001 struct {
	RuleID    string    `gorm:"primaryKey"`
	Mode      string    `gorm:"not null"`
	Lower     float64   `gorm:"not null"`
	Upper     float64   `gorm:"not null"`
	Version   int       `gorm:"not null"`
	UpdatedBy string    `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (fanControls202611260001) TableName() string { return "fan_controls" }

// createFanControls adds Fan control's saved settings: one row per rule,
// absent until first saved (the defaults apply until then).
func createFanControls() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202611260001_create_fan_controls",
		Migrate: func(tx *gorm.DB) error {
			return tx.Migrator().CreateTable(&fanControls202611260001{})
		},
		Rollback: func(tx *gorm.DB) error {
			return tx.Migrator().DropTable(&fanControls202611260001{})
		},
	}
}
