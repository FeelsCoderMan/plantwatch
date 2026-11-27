package repository_test

import "time"

// t0 is a fixed, whole-microsecond instant (Postgres stores microseconds).
var t0 = time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
