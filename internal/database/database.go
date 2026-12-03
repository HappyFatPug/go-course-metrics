package database

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type DBConnection interface {
	PingContext(context.Context) error
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	Close() error
}

type DB struct {
	db         DBConnection
	logger     *slog.Logger
	maxRetries int
	baseDelay  time.Duration
}

func NewDB(connStr string, logger *slog.Logger) (*DB, error) {
	db, err := sql.Open("pgx", connStr)
	if err != nil {
		return nil, err
	}

	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		return nil, err
	}

	m, err := migrate.NewWithDatabaseInstance("file://migrations", "postgres", driver)
	if err != nil {
		return nil, err
	}
	err = m.Up()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return nil, err
	}

	return &DB{
		db:         db,
		logger:     logger,
		maxRetries: 3,
		baseDelay:  1 * time.Second,
	}, nil
}

func (db *DB) Close(ctx context.Context) error {
	done := make(chan error, 1)

	go func() {
		done <- db.db.Close()
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return errors.New("DB connection close timeout reached")
	}
}

func (db *DB) PingContext(ctx context.Context) error {
	_, err := WithRetry(ctx, db.maxRetries, db.baseDelay, db.logger,
		func() (*any, error) {
			return nil, db.db.PingContext(ctx)
		},
	)
	return err
}

func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	query = db.cleanQuery(query)

	return WithRetry(ctx, db.maxRetries, db.baseDelay, db.logger,
		func() (sql.Result, error) {
			db.logger.Debug("sql", slog.String("query", query), slog.Any("args", args))
			return db.db.ExecContext(ctx, query, args...)
		},
	)
}

func (db *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	query = db.cleanQuery(query)
	db.logger.Debug("sql", slog.String("query", query), slog.Any("args", args))
	return db.db.QueryRowContext(ctx, query, args...)
}

func (db *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	query = db.cleanQuery(query)

	return WithRetry(ctx, db.maxRetries, db.baseDelay, db.logger,
		func() (*sql.Rows, error) {
			db.logger.Debug("sql", slog.String("query", query), slog.Any("args", args))
			return db.db.QueryContext(ctx, query, args...)
		},
	)
}

func (db *DB) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return WithRetry(ctx, db.maxRetries, db.baseDelay, db.logger,
		func() (*sql.Tx, error) {
			return db.db.BeginTx(ctx, nil)
		},
	)
}

func (db *DB) cleanQuery(query string) string {
	r := strings.NewReplacer("\n", "", "\r", "", "\t", "")
	return r.Replace(query)
}

func WithRetry[T any](
	ctx context.Context,
	maxRetries int,
	baseDelay time.Duration,
	logger *slog.Logger,
	fn func() (T, error),
) (T, error) {
	var zero T

	classifier := NewPostgresErrorClassifier()
	var lastErr error

	for retry := 0; retry <= maxRetries; retry++ {
		resp, err := fn()
		if err == nil {
			return resp, nil
		}
		lastErr = err

		if classifier.Classify(err) == NonRetriable || maxRetries == 0 {
			return zero, err
		} else if retry < maxRetries {
			delay := baseDelay * time.Duration(1+2*retry)
			logger.Warn("db error",
				slog.String("msg", err.Error()),
				slog.String("retry_delay", delay.String()))

			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return zero, ctx.Err()
			case <-timer.C:
			}
		}
	}

	logger.Warn("max retries reached", slog.String("msg", lastErr.Error()))
	return zero, lastErr
}
