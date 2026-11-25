package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/fancontrol"
)

// FanControl reads and writes Fan control's saved settings.
type FanControl struct {
	db *DB
}

// NewFanControl returns Fan control's settings on db.
func NewFanControl(db *DB) *FanControl {
	return &FanControl{db: db}
}

// Load returns rule's saved settings, or defaults (version 0) if never saved.
func (s *FanControl) Load(ctx context.Context, rule string, defaults fancontrol.Settings) (fancontrol.Saved, error) {
	var row fanControlRow
	err := s.db.gorm.WithContext(ctx).Where(&fanControlRow{RuleID: rule}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fancontrol.Saved{Settings: defaults}, nil
	}
	if err != nil {
		return fancontrol.Saved{}, fmt.Errorf("load fan control: %w", err)
	}
	return row.toSaved(), nil
}

// Save stores settings for rule as the version after basedOn, the version
// its editor started from. If the stored version isn't basedOn (someone
// saved meanwhile) nothing changes and the error is ErrSettingsChanged.
func (s *FanControl) Save(ctx context.Context, rule string, settings fancontrol.Settings, basedOn int, actor string, at time.Time) (fancontrol.Saved, error) {
	row := toFanControlRow(rule, fancontrol.Saved{Settings: settings, Version: basedOn + 1, UpdatedBy: actor, UpdatedAt: at})
	saved, err := s.write(ctx, row, basedOn)
	if err != nil {
		return fancontrol.Saved{}, fmt.Errorf("save fan control: %w", err)
	}
	if !saved {
		return fancontrol.Saved{}, fancontrol.ErrSettingsChanged
	}
	return row.toSaved(), nil
}

// write inserts the first version, or updates the row still at basedOn;
// it reports whether a row was written.
func (s *FanControl) write(ctx context.Context, row fanControlRow, basedOn int) (bool, error) {
	db := s.db.gorm.WithContext(ctx)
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

func toFanControlRow(rule string, s fancontrol.Saved) fanControlRow {
	return fanControlRow{
		RuleID: rule, Mode: string(s.Mode), Lower: s.Band.Lower, Upper: s.Band.Upper,
		Version: s.Version, UpdatedBy: s.UpdatedBy, UpdatedAt: s.UpdatedAt,
	}
}

func (r fanControlRow) toSaved() fancontrol.Saved {
	return fancontrol.Saved{
		Settings:  fancontrol.Settings{Mode: fancontrol.Mode(r.Mode), Band: fancontrol.Band{Lower: r.Lower, Upper: r.Upper}},
		Version:   r.Version,
		UpdatedBy: r.UpdatedBy,
		UpdatedAt: r.UpdatedAt.UTC(),
	}
}
