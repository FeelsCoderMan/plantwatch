package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres/migrations"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/repository"
)

func TestMeasurements_Latest(t *testing.T) {
	tests := map[string]struct {
		batches [][]measurement.Measurement
		want    []measurement.Measurement
	}{
		"nothing recorded": {
			want: []measurement.Measurement{},
		},
		"newest value per Quantity wins": {
			batches: [][]measurement.Measurement{
				{temp(20.0, t0), hum(40.0, t0)},
				{temp(21.0, t0.Add(time.Second)), hum(41.0, t0.Add(time.Second))},
				{temp(22.0, t0.Add(2*time.Second)), hum(42.0, t0.Add(2*time.Second))},
			},
			want: []measurement.Measurement{hum(42.0, t0.Add(2*time.Second)), temp(22.0, t0.Add(2*time.Second))},
		},
		"batches recorded out of time order": {
			batches: [][]measurement.Measurement{
				{temp(25.0, t0.Add(5*time.Second))},
				{temp(19.0, t0)},
			},
			want: []measurement.Measurement{temp(25.0, t0.Add(5*time.Second))},
		},
	}

	db := connect(t)
	mustMigrate(t, migrations.Up, db)
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := repository.NewMeasurements(db)
			emptyDatabase(t, db)
			for _, b := range tc.batches {
				if err := repo.Record(ctx, b); err != nil {
					t.Fatalf("record: %v", err)
				}
			}

			got, err := repo.Latest(ctx)
			if err != nil {
				t.Fatalf("latest: %v", err)
			}
			if diff := cmp.Diff(tc.want, got, equalTimes, byQuantity); diff != "" {
				t.Fatalf("latest mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
