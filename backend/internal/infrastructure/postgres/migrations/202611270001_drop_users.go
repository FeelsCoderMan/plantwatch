package migrations

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// dropUsers removes the users table: Users, their passwords and what they may
// do now live in the identity service's own database (ADR 0011). Rolling back
// recreates the table empty, as 202611250002 made it, so the chain still goes
// down and up; the Users themselves stay in the identity service.
func dropUsers() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202611270001_drop_users",
		Migrate: func(tx *gorm.DB) error {
			return tx.Migrator().DropTable(&users202611250002{})
		},
		Rollback: func(tx *gorm.DB) error {
			return tx.Migrator().CreateTable(&users202611250002{})
		},
	}
}
