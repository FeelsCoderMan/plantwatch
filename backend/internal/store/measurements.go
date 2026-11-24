package store

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm/clause"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
)

// Measurements stores and reads Measurements.
type Measurements struct {
	db *DB
}

// NewMeasurements returns the Measurement repository on db.
func NewMeasurements(db *DB) *Measurements {
	return &Measurements{db: db}
}

// Record inserts one Poll's batch in a single statement.
func (m *Measurements) Record(ctx context.Context, batch []measurement.Measurement) error {
	rows := make([]measurementRow, len(batch))
	for i, mm := range batch {
		rows[i] = toRow(mm)
	}
	if err := m.db.gorm.WithContext(ctx).Create(&rows).Error; err != nil {
		return fmt.Errorf("record measurements: %w", err)
	}
	return nil
}

// Latest returns the newest Measurement per Device and Quantity; empty, not
// nil, when nothing is stored. It lists the Device/Quantity pairs, then takes
// the newest row of each: one small query per pair, all through GORM's API.
func (m *Measurements) Latest(ctx context.Context) ([]measurement.Measurement, error) {
	pairs, err := m.pairs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]measurement.Measurement, 0, len(pairs))
	for _, pair := range pairs {
		newest, err := m.newest(ctx, pair)
		if err != nil {
			return nil, err
		}
		out = append(out, newest.toMeasurement())
	}
	return out, nil
}

// pairs lists every Device/Quantity combination that has Measurements.
func (m *Measurements) pairs(ctx context.Context) ([]measurementRow, error) {
	var pairs []measurementRow
	if err := m.db.gorm.WithContext(ctx).Model(&measurementRow{}).Distinct(columnDevice, columnQuantity).Find(&pairs).Error; err != nil {
		return nil, fmt.Errorf("list measurement pairs: %w", err)
	}
	return pairs, nil
}

// newest returns the most recent row for pair's Device and Quantity.
func (m *Measurements) newest(ctx context.Context, pair measurementRow) (measurementRow, error) {
	var row measurementRow
	err := m.db.gorm.WithContext(ctx).
		Where(&measurementRow{Device: pair.Device, Quantity: pair.Quantity}).
		Order(clause.OrderByColumn{Column: clause.Column{Name: columnMeasuredAt}, Desc: true}).
		Take(&row).Error
	if err != nil {
		return measurementRow{}, fmt.Errorf("newest %s %s: %w", pair.Device, pair.Quantity, err)
	}
	return row, nil
}

// measurementRow is how a Measurement is stored. The domain type carries no
// storage tags; the migration keeps its own frozen copy of this shape.
type measurementRow struct {
	ID         uint64
	Device     string
	Quantity   string
	Value      float64
	MeasuredAt time.Time
}

// TableName is the table measurementRow maps to.
func (measurementRow) TableName() string { return measurementsTable }

func toRow(m measurement.Measurement) measurementRow {
	return measurementRow{Device: string(m.Device), Quantity: string(m.Quantity), Value: m.Value, MeasuredAt: m.MeasuredAt}
}

func (r measurementRow) toMeasurement() measurement.Measurement {
	return measurement.Measurement{
		Device: measurement.Device(r.Device), Quantity: measurement.Quantity(r.Quantity),
		Value: r.Value, MeasuredAt: r.MeasuredAt.UTC(),
	}
}
