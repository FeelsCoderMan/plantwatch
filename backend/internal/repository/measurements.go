package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm/clause"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
)

// Measurements stores and reads Measurements.
type Measurements struct {
	db *postgres.DB
}

// NewMeasurements returns the Measurement repository on db.
func NewMeasurements(db *postgres.DB) *Measurements {
	return &Measurements{db: db}
}

// Record inserts one Poll's batch in a single statement.
func (m *Measurements) Record(ctx context.Context, batch []measurement.Measurement) error {
	rows := make([]measurementRow, len(batch))
	for i, mm := range batch {
		rows[i] = toMeasurementRow(mm)
	}
	if err := session(ctx, m.db).Create(&rows).Error; err != nil {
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

// History returns the Measurements matching q, oldest first; Measurements
// taken at the same instant come in Quantity order. Empty, not nil, when none.
func (m *Measurements) History(ctx context.Context, q measurement.HistoryQuery) ([]measurement.Measurement, error) {
	var rows []measurementRow
	err := session(ctx, m.db).
		Where(&measurementRow{Device: string(q.Device), Quantity: string(q.Quantity)}). // empty fields are skipped
		Where(clause.Gte{Column: clause.Column{Name: columnMeasuredAt}, Value: q.From}).
		Where(clause.Lt{Column: clause.Column{Name: columnMeasuredAt}, Value: q.To}).
		Order(clause.OrderBy{Columns: []clause.OrderByColumn{
			{Column: clause.Column{Name: columnMeasuredAt}},
			{Column: clause.Column{Name: columnQuantity}},
		}}).
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("measurement history: %w", err)
	}
	out := make([]measurement.Measurement, len(rows))
	for i, r := range rows {
		out[i] = r.toMeasurement()
	}
	return out, nil
}

// pairs lists every Device/Quantity combination that has Measurements.
func (m *Measurements) pairs(ctx context.Context) ([]measurementRow, error) {
	var pairs []measurementRow
	if err := session(ctx, m.db).Model(&measurementRow{}).Distinct(columnDevice, columnQuantity).Find(&pairs).Error; err != nil {
		return nil, fmt.Errorf("list measurement pairs: %w", err)
	}
	return pairs, nil
}

// newest returns the most recent row for pair's Device and Quantity.
func (m *Measurements) newest(ctx context.Context, pair measurementRow) (measurementRow, error) {
	var row measurementRow
	err := session(ctx, m.db).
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

func toMeasurementRow(m measurement.Measurement) measurementRow {
	return measurementRow{Device: string(m.Device), Quantity: string(m.Quantity), Value: m.Value, MeasuredAt: m.MeasuredAt}
}

func (r measurementRow) toMeasurement() measurement.Measurement {
	return measurement.Measurement{
		Device: device.Device(r.Device), Quantity: measurement.Quantity(r.Quantity),
		Value: r.Value, MeasuredAt: r.MeasuredAt.UTC(),
	}
}
