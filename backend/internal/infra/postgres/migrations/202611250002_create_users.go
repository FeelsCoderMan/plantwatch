package migrations

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// users202611250002 is the users table as this migration creates it. Frozen:
// later schema changes get new migrations, never edits here. A later one moves
// Users to the identity service and drops this table.
type users202611250002 struct {
	ID           uint64 `gorm:"primaryKey;autoIncrement"`
	Username     string `gorm:"not null;uniqueIndex"`
	PasswordHash string `gorm:"not null"` // bcrypt, never the password
	Role         string `gorm:"not null"`
}

func (users202611250002) TableName() string { return "users" }

// createUsers adds the users table: the seeded demo Users who can sign in.
func createUsers() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202611250002_create_users",
		Migrate: func(tx *gorm.DB) error {
			return tx.Migrator().CreateTable(&users202611250002{})
		},
		Rollback: func(tx *gorm.DB) error {
			return tx.Migrator().DropTable(&users202611250002{})
		},
	}
}
