package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
)

// FanControl reads and writes Fan control's saved settings.
type FanControl struct {
	db *postgres.DB
}

// NewFanControl returns Fan control's settings on db.
func NewFanControl(db *postgres.DB) *FanControl {
	return &FanControl{db: db}
}

// Load returns rule's saved settings, or defaults (version 0) if never saved.
func (fc *FanControl) Load(ctx context.Context, rule string, defaults control.Settings) (control.Saved, error) {
	var row fanControlRow
	err := session(ctx, fc.db).Where(&fanControlRow{RuleID: rule}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return control.Saved{Settings: defaults}, nil
	}
	if err != nil {
		return control.Saved{}, fmt.Errorf("load fan control: %w", err)
	}
	return row.toSaved(), nil
}

// Save stores settings for rule as the version after basedOn, the version
// its editor started from. If the stored version isn't basedOn (someone
// saved meanwhile) nothing changes and the error is ErrSettingsChanged.
func (fc *FanControl) Save(ctx context.Context, rule string, settings control.Settings, basedOn int, actor string, at time.Time) (control.Saved, error) {
	row := toFanControlRow(rule, control.Saved{Settings: settings, Version: basedOn + 1, UpdatedBy: actor, UpdatedAt: at})
	saved, err := fc.write(ctx, row, basedOn)
	if err != nil {
		return control.Saved{}, fmt.Errorf("save fan control: %w", err)
	}
	if !saved {
		return control.Saved{}, control.ErrSettingsChanged
	}
	return row.toSaved(), nil
}

// write inserts the first version, or updates the row still at basedOn;
// it reports whether a row was written.
func (fc *FanControl) write(ctx context.Context, row fanControlRow, basedOn int) (bool, error) {
	db := session(ctx, fc.db)
	var result *gorm.DB
	if isFirstSave(basedOn) {
		result = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	} else {
		result = db.Model(&fanControlRow{}).
			Where(&fanControlRow{RuleID: row.RuleID, Version: basedOn}).
			Updates(&row)
	}
	return result.RowsAffected == 1, result.Error
}

// isFirstSave reports whether a save starts from the never-saved defaults.
func isFirstSave(basedOn int) bool {
	return basedOn == 0
}

// fanControlRow is one row of fanControlsTable.
type fanControlRow struct {
	RuleID    string `gorm:"primaryKey"`
	Mode      string
	Lower     float64
	Upper     float64
	Version   int
	UpdatedBy string
	UpdatedAt time.Time `gorm:"autoUpdateTime:false"`
}

func (fanControlRow) TableName() string { return fanControlsTable }

func toFanControlRow(rule string, s control.Saved) fanControlRow {
	return fanControlRow{
		RuleID: rule, Mode: string(s.Mode), Lower: s.Band.Lower, Upper: s.Band.Upper,
		Version: s.Version, UpdatedBy: s.UpdatedBy, UpdatedAt: s.UpdatedAt,
	}
}

func (r fanControlRow) toSaved() control.Saved {
	return control.Saved{
		Settings:  control.Settings{Mode: control.Mode(r.Mode), Band: control.Band{Lower: r.Lower, Upper: r.Upper}},
		Version:   r.Version,
		UpdatedBy: r.UpdatedBy,
		UpdatedAt: r.UpdatedAt.UTC(),
	}
}
