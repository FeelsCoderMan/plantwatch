package postgres

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
)

// Users reads and writes the Users who can sign in.
type Users struct {
	db *DB
}

// NewUsers returns the Users store on db.
func NewUsers(db *DB) *Users {
	return &Users{db: db}
}

// Save adds each User, or replaces the password hash and Role of one that
// exists, by username.
func (u *Users) Save(ctx context.Context, users []access.User) error {
	rows := make([]userRow, len(users))
	for i, user := range users {
		rows[i] = userRow{Username: user.Username, PasswordHash: user.PasswordHash, Role: string(user.Role)}
	}
	err := u.db.gorm.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: columnUsername}},
		DoUpdates: clause.AssignmentColumns([]string{columnPasswordHash, columnRole}),
	}).Create(&rows).Error
	if err != nil {
		return fmt.Errorf("save users: %w", err)
	}
	return nil
}

// Find returns the User named username; found is false when there is none.
// An empty username is never found (GORM would ignore it as a condition).
func (u *Users) Find(ctx context.Context, username string) (user access.User, found bool, err error) {
	if username == "" {
		return access.User{}, false, nil
	}
	var row userRow
	err = u.db.gorm.WithContext(ctx).Where(&userRow{Username: username}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return access.User{}, false, nil
	}
	if err != nil {
		return access.User{}, false, fmt.Errorf("find user: %w", err)
	}
	return access.User{Username: row.Username, PasswordHash: row.PasswordHash, Role: access.Role(row.Role)}, true, nil
}

// userRow is one row of usersTable.
type userRow struct {
	ID           uint64
	Username     string
	PasswordHash string
	Role         string
}

func (userRow) TableName() string { return usersTable }
