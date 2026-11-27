// Package repository is the repository layer: one repository per table of the
// device database (Measurements, Events, Fan control settings), each built
// from the connection infrastructure/postgres opens and querying through GORM
// (ADR 0012). Each satisfies an interface its consumer declares (a service's
// Store, a handler's reader); app wires them.
package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
)

// session is db's GORM handle bound to ctx: where every repository query starts.
func session(ctx context.Context, db *postgres.DB) *gorm.DB {
	return db.Gorm().WithContext(ctx)
}
