package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres/migrations"
)

func TestMeasurements_History(t *testing.T) {
	// Recorded for every case: temperature at t0, t0+1s, t0+2s; humidity at t0+1s.
	recorded := [][]measurement.Measurement{
		{temp(20.0, t0)},
		{temp(21.0, at(1)), hum(40.0, at(1))},
		{temp(22.0, at(2))},
	}

	tests := map[string]struct {
		query measurement.HistoryQuery
		want  []measurement.Measurement
	}{
		"window includes from and excludes to": {
			query: measurement.HistoryQuery{From: t0, To: at(2)},
			want:  []measurement.Measurement{temp(20.0, t0), hum(40.0, at(1)), temp(21.0, at(1))}, // same instant: by Quantity name
		},
		"quantity filter": {
			query: measurement.HistoryQuery{Quantity: measurement.QuantityTemperature, From: t0, To: at(3)},
			want:  []measurement.Measurement{temp(20.0, t0), temp(21.0, at(1)), temp(22.0, at(2))},
		},
		"device filter matching nothing": {
			query: measurement.HistoryQuery{Device: "thermocouple", From: t0, To: at(3)},
			want:  []measurement.Measurement{},
		},
		"window with nothing in it": {
			query: measurement.HistoryQuery{From: at(10), To: at(20)},
			want:  []measurement.Measurement{},
		},
		"oldest first": {
			query: measurement.HistoryQuery{Device: device.Sensor, Quantity: measurement.QuantityTemperature, From: t0, To: at(3)},
			want:  []measurement.Measurement{temp(20.0, t0), temp(21.0, at(1)), temp(22.0, at(2))},
		},
	}

	db := connect(t)
	mustMigrate(t, migrations.Up, db)
	repo := postgres.NewMeasurements(db)
	for _, b := range recorded {
		if err := repo.Record(context.Background(), b); err != nil {
			t.Fatalf("record: %v", err)
		}
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := repo.History(context.Background(), tc.query)
			if err != nil {
				t.Fatalf("history: %v", err)
			}
			if diff := cmp.Diff(tc.want, got, equalTimes); diff != "" { // exact order: oldest first, then Quantity
				t.Fatalf("history mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// at returns t0 plus n seconds.
func at(n int) time.Time { return t0.Add(time.Duration(n) * time.Second) }
