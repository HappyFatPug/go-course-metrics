package database

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type DB struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewDB(connStr string, logger *slog.Logger) (*DB, error) {
	db, err := sql.Open("pgx", connStr)
	if err != nil {
		return nil, err
	}

	return &DB{db, logger}, nil
}

func (db *DB) PingContext(ctx context.Context) error {
	return db.db.PingContext(ctx)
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

func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	query = db.cleanQuery(query)
	db.logger.Debug("sql", slog.String("query", query), slog.Any("args", args))
	return db.db.ExecContext(ctx, query, args...)
}

func (db *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	query = db.cleanQuery(query)
	db.logger.Debug("sql", slog.String("query", query), slog.Any("args", args))
	return db.db.QueryRowContext(ctx, query, args...)
}

func (db *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	query = db.cleanQuery(query)
	db.logger.Debug("sql", slog.String("query", query), slog.Any("args", args))
	return db.db.QueryContext(ctx, query, args...)
}

func (db *DB) cleanQuery(query string) string {
	r := strings.NewReplacer("\n", "", "\r", "", "\t", "")
	return r.Replace(query)
}

func (db *DB) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return db.db.BeginTx(ctx, nil)
}
