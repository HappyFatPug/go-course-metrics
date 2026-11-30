package repository

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/HappyFatPug/go-course-metrics/internal/database"
	models "github.com/HappyFatPug/go-course-metrics/internal/model"
)

type DB interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	BeginTx(context.Context) (*sql.Tx, error)
}

type PostgresMetricRepository struct {
	db     DB
	logger *slog.Logger
}

func NewPostgresMetricRepository(db DB, logger *slog.Logger) *PostgresMetricRepository {
	return &PostgresMetricRepository{db, logger}
}

func (r *PostgresMetricRepository) Find(ctx context.Context, mType, name string) (*models.Metrics, bool) {
	ctx, cancel := r.defaultTimeoutCtx(ctx)
	defer cancel()

	query := "SELECT id, type, delta, value FROM metric where id=$1 and type=$2"

	// row := r.db.QueryRowContext(ctx, query, name, mType)
	var m models.Metrics
	// err := row.Scan(&m.ID, &m.MType, &m.Delta, &m.Value)

	_, err := database.WithRetry(ctx, 3, r.logger, func() (any, error) {
		row := r.db.QueryRowContext(ctx, query, name, mType)
		err := row.Scan(&m.ID, &m.MType, &m.Delta, &m.Value)
		return nil, err
	})

	if err != nil {
		r.logger.Warn("db query error", slog.String("msg", err.Error()))
		return nil, false
	}
	return &m, true
}

func (r *PostgresMetricRepository) Save(ctx context.Context, m *models.Metrics) error {
	ctx, cancel := r.defaultTimeoutCtx(ctx)
	defer cancel()

	query := `INSERT INTO metric (id, type, delta, value) 
				VALUES ($1, $2, $3, $4) 
				ON CONFLICT (id, type) 
				DO UPDATE SET 
					delta = $3,
					value = $4`

	_, err := r.db.ExecContext(ctx, query, m.ID, m.MType, m.Delta, m.Value)
	if err != nil {
		r.logger.Warn("db insert error", slog.String("msg", err.Error()))
		return err
	}

	return nil
}

func (r *PostgresMetricRepository) GetAll(ctx context.Context) []models.Metrics {
	ctx, cancel := r.defaultTimeoutCtx(ctx)
	defer cancel()

	var metrics []models.Metrics

	query := "SELECT id, type, delta, value FROM metric;"

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		r.logger.Warn("db query error", slog.String("msg", err.Error()))
		return nil
	}
	defer rows.Close()

	for rows.Next() {
		var m models.Metrics
		err = rows.Scan(&m.ID, &m.MType, &m.Delta, &m.Value)
		if err != nil {
			r.logger.Warn("db reading error", slog.String("msg", err.Error()))
			return nil
		}

		metrics = append(metrics, m)
	}

	err = rows.Err()
	if err != nil {
		r.logger.Warn("db reading error", slog.String("msg", err.Error()))
		return nil
	}

	return metrics
}

func (r *PostgresMetricRepository) SaveUpdatePlural(ctx context.Context, metrics []models.Metrics) error {
	tx, err := r.db.BeginTx(ctx)
	if err != nil {
		return err
	}

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO metric (id, type, delta, value) 
		VALUES ($1, $2, $3, $4) 
		ON CONFLICT (id, type) 
		DO UPDATE SET 
			delta = metric.delta + EXCLUDED.delta,
			value = $4
	`)
	if err != nil {
		return err
	}

	for _, m := range metrics {
		_, err := stmt.ExecContext(ctx, m.ID, m.MType, m.Delta, m.Value)
		if err != nil {
			tx.Rollback()
			return err
		}
	}

	return tx.Commit()
}

func (r *PostgresMetricRepository) defaultTimeoutCtx(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 10*time.Second)
}
