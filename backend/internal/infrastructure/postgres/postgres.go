// Package postgres is the infrastructure around PostgreSQL through GORM: it
// connects to the device database (retrying until it answers), pings and
// closes it, and runs its migrations. It holds no queries: those are the
// repository package's (ADR 0012).
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres/migrations"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Options are what the connection needs: where the database is, who signs
// in, and how long to keep retrying the first connection. config.Postgres
// has the same fields, so apps convert it directly.
type Options struct {
	Host           string
	Port           int
	User           string
	Password       string
	DB             string
	SSLMode        string
	ConnectTimeout time.Duration
}

// DB is the device database handle.
type DB struct {
	gorm *gorm.DB
}

// Connect opens the database, retrying with exponential backoff until it
// answers or pg.ConnectTimeout elapses. Every attempt runs under that deadline,
// so a hanging attempt cannot outlive it. Compose already waits for Postgres
// to be healthy; the retry covers restarts and slow starts.
func Connect(ctx context.Context, pg Options, log *logger.Logger) (*DB, error) {
	ctx, cancel := context.WithTimeout(ctx, pg.ConnectTimeout)
	defer cancel()

	gormLogs := newGormLogAdapter(log.With(logger.String("component", "gorm")))
	wait := connectRetryStart
	for attempt := 1; ; attempt++ {
		g, err := open(ctx, pg, gormLogs)
		if err == nil {
			log.Info(ctx, eventDatabaseConnected, "database connected", logger.Int("attempt", attempt))
			return &DB{gorm: g}, nil
		}
		log.Warn(ctx, eventDatabaseConnectRetry, "database not reachable, retrying",
			logger.Int("attempt", attempt), logger.Duration("retry_in", wait), logger.Err(err))

		if !sleep(ctx, wait) {
			return nil, fmt.Errorf("database not reachable within %s: %w", pg.ConnectTimeout, err)
		}
		wait = min(wait*2, connectRetryMax)
	}
}

// Open connects (see Connect). The returned close function logs, rather than
// returns, its error, so callers can simply defer it.
func Open(ctx context.Context, pg Options, log *logger.Logger) (*DB, func(), error) {
	db, err := Connect(ctx, pg, log)
	if err != nil {
		return nil, nil, err
	}
	closeDB := func() {
		if err := db.Close(); err != nil {
			log.Error(ctx, eventDatabaseCloseFailed, "closing database", err)
		}
	}
	return db, closeDB, nil
}

// Ping reports whether the database answers.
func (db *DB) Ping(ctx context.Context) error {
	sqlDB, err := db.sqlDB()
	if err != nil {
		return err
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

// Gorm returns the underlying GORM handle, for the repositories.
func (db *DB) Gorm() *gorm.DB { return db.gorm }

// MigrateUp applies every pending migration (see migrations.Up).
func (db *DB) MigrateUp(ctx context.Context, log *logger.Logger) error {
	return migrations.Up(ctx, db.gorm, log)
}

// MigrateDown rolls back the last applied migration (see migrations.Down).
func (db *DB) MigrateDown(ctx context.Context, log *logger.Logger) error {
	return migrations.Down(ctx, db.gorm, log)
}

// Close releases the connection pool.
func (db *DB) Close() error {
	sqlDB, err := db.sqlDB()
	if err != nil {
		return err
	}
	if err := sqlDB.Close(); err != nil {
		return fmt.Errorf("close database: %w", err)
	}
	return nil
}

// open makes one connection attempt bounded by ctx: the pool is created
// without connecting, PingContext connects under ctx, and only then is GORM
// attached (its own ping takes no context, so it is disabled).
func open(ctx context.Context, pg Options, gormLogs gormlogger.Interface) (*gorm.DB, error) {
	sqlDB, err := sql.Open(pgxDriverName, dsn(pg))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("connect database: %w", err)
	}
	g, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger:               gormLogs,
		DisableAutomaticPing: true,
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("attach gorm: %w", err)
	}
	return g, nil
}

// sqlDB returns the database/sql pool behind GORM.
func (db *DB) sqlDB() (*sql.DB, error) {
	sqlDB, err := db.gorm.DB()
	if err != nil {
		return nil, fmt.Errorf("get database pool: %w", err)
	}
	return sqlDB, nil
}

func dsn(pg Options) string {
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		pg.Host, pg.Port, pg.User, pg.Password, pg.DB, pg.SSLMode)
}

// sleep waits for d, returning false if ctx ends first.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
