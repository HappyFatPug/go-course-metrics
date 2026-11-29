package repository

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	models "github.com/HappyFatPug/go-course-metrics/internal/model"
)

type DB interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type PostgresMetricRepository struct {
	db     DB
	logger *slog.Logger
}

func NewPostgresMetricRepository(db DB, logger *slog.Logger) *PostgresMetricRepository {
	return &PostgresMetricRepository{db, logger}
}

func (r *PostgresMetricRepository) Find(mType, name string, parent context.Context) (*models.Metrics, bool) {
	ctx, cancel := r.defaultTimeoutCtx(parent)
	defer cancel()

	query := "SELECT id, type, delta, value FROM metric where id=$1 and type=$2"

	row := r.db.QueryRowContext(ctx, query, name, mType)
	var m models.Metrics
	err := row.Scan(&m.ID, &m.MType, &m.Delta, &m.Value)
	if err != nil {
		r.logger.Debug("db query error", slog.String("msg", err.Error()))
		return nil, false
	}
	return &m, true
}

func (r *PostgresMetricRepository) Save(m *models.Metrics) error {
	return nil
}

func (r *PostgresMetricRepository) GetAll() []models.Metrics {
	return nil
}

func (r *PostgresMetricRepository) defaultTimeoutCtx(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 1*time.Second)
}
