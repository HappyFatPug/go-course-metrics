package repository

import (
	"context"

	"github.com/HappyFatPug/go-course-metrics/internal/config"
	models "github.com/HappyFatPug/go-course-metrics/internal/model"
)

type Store interface {
	Dump([]models.Metrics) error
	ListStored() ([]models.Metrics, error)
}

type Repository interface {
	Find(ctx context.Context, mType, name string) (*models.Metrics, bool)
	SaveUpdate(context.Context, *models.Metrics) error
	GetAll(context.Context) []models.Metrics
	SaveUpdatePlural(context.Context, []models.Metrics) error
}

type StorableMetricsRepository struct {
	Repository
	Store
	Sync bool
}

func NewStorableMetricsRepository(repo Repository, store Store, cfg *config.StoreConfig) (*StorableMetricsRepository, error) {
	r := StorableMetricsRepository{
		repo,
		store,
		cfg.StoreInterval == 0,
	}

	if cfg.Restore {
		err := r.RestoreDump(context.Background())
		if err != nil {
			return nil, err
		}
	}

	return &r, nil
}

func (r *StorableMetricsRepository) Save(ctx context.Context, m *models.Metrics) error {
	err := r.Repository.SaveUpdate(ctx, m)
	if err != nil {
		return err
	}

	if r.Sync {
		return r.CreateDump(ctx)
	}

	return nil
}

func (r *StorableMetricsRepository) CreateDump(ctx context.Context) error {
	err := r.Dump(r.GetAll(ctx))
	if err != nil {
		return err
	}

	return nil
}

func (r *StorableMetricsRepository) RestoreDump(ctx context.Context) error {
	ms, err := r.ListStored()
	if err != nil {
		return err
	}
	for _, m := range ms {
		err := r.Repository.SaveUpdate(ctx, &m)
		if err != nil {
			return err
		}
	}

	return nil
}
