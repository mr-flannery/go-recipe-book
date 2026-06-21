package db

import (
	"database/sql"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/XSAM/otelsql"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/lib/pq"
	"github.com/mr-flannery/go-recipe-book/src/config"
	"github.com/mr-flannery/go-recipe-book/src/utils"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

var pool *sql.DB

func getConnectionString() string {
	cfg := config.GetConfig()

	if cfg.DatabasePublicURL != "" {
		slog.Info("Using DATABASE_PUBLIC_URL for database connection")
		return cfg.DatabasePublicURL
	}

	slog.Info("Using config for database connection")
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		cfg.DB.Host,
		cfg.DB.Port,
		cfg.DB.User,
		cfg.DB.Password,
		cfg.DB.Name,
		cfg.DB.SSLMode,
	)
}

func InitPool() (*sql.DB, error) {
	if pool != nil {
		return pool, nil
	}

	connectionString := getConnectionString()

	db, err := otelsql.Open("postgres", connectionString,
		otelsql.WithAttributes(semconv.DBSystemPostgreSQL),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)

	pool = db
	return pool, nil
}

// PingPool verifies the pool can reach the database. Open() does not establish
// a connection, so callers that need to confirm reachability must call this.
func PingPool() error {
	if pool == nil {
		return fmt.Errorf("pool not initialized")
	}
	return pool.Ping()
}

func GetPool() *sql.DB {
	return pool
}

func ClosePool() error {
	if pool != nil {
		return pool.Close()
	}
	return nil
}

func GetConnection() (*sql.DB, error) {
	return sql.Open("postgres", getConnectionString())
}

func RunMigrations() error {
	var db *sql.DB
	var err error

	maxRetries := 30
	for i := 0; i < maxRetries; i++ {
		db, err = GetConnection()
		if err != nil {
			slog.Error("Failed to connect to database, retrying...", "attempt", i+1, "max_attempts", maxRetries, "error", err)
			time.Sleep(time.Second)
			continue
		}

		if err = db.Ping(); err != nil {
			slog.Error("Database not ready, retrying...", "attempt", i+1, "max_attempts", maxRetries, "error", err)
			db.Close()
			time.Sleep(time.Second)
			continue
		}

		break
	}

	if err != nil {
		slog.Error("Failed to connect to database after retries", "error", err, "attempts", maxRetries)
		return err
	}
	defer db.Close()

	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		slog.Error("Failed to create migration driver", "error", err)
		return err
	}

	migrationsPath := filepath.Join(utils.GetBasePath(), "src", "db", "migrations")
	m, err := migrate.NewWithDatabaseInstance(
		"file://"+migrationsPath,
		"postgres",
		driver,
	)
	if err != nil {
		slog.Error("Failed to initialize migrations", "error", err)
		return err
	}

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		slog.Error("Failed to apply migrations", "error", err)
		return err
	}

	slog.Info("Migrations applied successfully")
	return nil
}
