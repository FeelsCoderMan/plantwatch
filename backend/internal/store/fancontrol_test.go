package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

func TestFanControlSettings(t *testing.T) {
	defaults := fancontrol.Settings{Mode: fancontrol.ModeAuto, Band: fancontrol.Band{Lower: 27, Upper: 30}}
	manual := fancontrol.Settings{Mode: fancontrol.ModeManual, Band: fancontrol.Band{Lower: 26, Upper: 29}}
	cooler := fancontrol.Settings{Mode: fancontrol.ModeAuto, Band: fancontrol.Band{Lower: 24.5, Upper: 26}}
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }

	type save struct {
		settings fancontrol.Settings
		basedOn  int
		actor    string
		at       time.Time
		wantErr  error
	}
	tests := map[string]struct {
		saves []save
		want  fancontrol.Saved
	}{
		"a fresh database has the defaults, never saved": {
			want: fancontrol.Saved{Settings: defaults, Version: 0},
		},
		"the first save is version 1, with who saved it and when": {
			saves: []save{{settings: manual, basedOn: 0, actor: "operator", at: at(1)}},
			want:  fancontrol.Saved{Settings: manual, Version: 1, UpdatedBy: "operator", UpdatedAt: at(1)},
		},
		"a save based on the current version bumps it": {
			saves: []save{
				{settings: manual, basedOn: 0, actor: "operator", at: at(1)},
				{settings: cooler, basedOn: 1, actor: "operator2", at: at(2)},
			},
			want: fancontrol.Saved{Settings: cooler, Version: 2, UpdatedBy: "operator2", UpdatedAt: at(2)},
		},
		"a save based on an older version is refused and changes nothing": {
			saves: []save{
				{settings: manual, basedOn: 0, actor: "operator", at: at(1)},
				{settings: cooler, basedOn: 1, actor: "operator2", at: at(2)},
				{settings: defaults, basedOn: 1, actor: "operator", at: at(3), wantErr: fancontrol.ErrSettingsChanged},
			},
			want: fancontrol.Saved{Settings: cooler, Version: 2, UpdatedBy: "operator2", UpdatedAt: at(2)},
		},
		"a first save made after someone else's is refused too": {
			saves: []save{
				{settings: manual, basedOn: 0, actor: "operator", at: at(1)},
				{settings: cooler, basedOn: 0, actor: "operator2", at: at(2), wantErr: fancontrol.ErrSettingsChanged},
			},
			want: fancontrol.Saved{Settings: manual, Version: 1, UpdatedBy: "operator", UpdatedAt: at(1)},
		},
	}

	db := connect(t)
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			emptyDatabase(t, db)
			for _, s := range tc.saves {
				_, err := store.NewFanControl(db).Save(t.Context(), fancontrol.RuleFan1, s.settings, s.basedOn, s.actor, s.at)
				if !errors.Is(err, s.wantErr) {
					t.Fatalf("save err = %v, want %v", err, s.wantErr)
				}
			}

			got, err := store.NewFanControl(db).Load(t.Context(), fancontrol.RuleFan1, defaults) // a new store: as after a restart
			if err != nil {
				t.Fatalf("load: %v", err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("settings mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
