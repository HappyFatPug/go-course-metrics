package repository

import (
	"context"
	"errors"
	"sync"

	models "github.com/HappyFatPug/go-course-metrics/internal/model"
)

type InMemMetricsRepository struct {
	gaugeBuf   map[string]float64
	gaugeMu    sync.Mutex
	counterBuf map[string]int64
	counterMu  sync.Mutex
}

func NewInMemMetricsRepository() *InMemMetricsRepository {
	return &InMemMetricsRepository{
		gaugeBuf:   make(map[string]float64),
		counterBuf: make(map[string]int64),
	}
}

func (repo *InMemMetricsRepository) Find(_ context.Context, mType, name string) (*models.Metrics, bool) {
	switch mType {
	case models.Counter:
		repo.counterMu.Lock()
		defer repo.counterMu.Unlock()
		value, ok := repo.counterBuf[name]
		if ok {
			return &models.Metrics{ID: name, MType: models.Counter, Delta: &value}, ok
		}
	case models.Gauge:
		repo.gaugeMu.Lock()
		defer repo.gaugeMu.Unlock()
		value, ok := repo.gaugeBuf[name]
		if ok {
			return &models.Metrics{ID: name, MType: models.Gauge, Value: &value}, ok
		}
	}
	return nil, false
}

func (repo *InMemMetricsRepository) SaveUpdate(_ context.Context, m *models.Metrics) error {
	if m.Value == nil && m.MType == models.Gauge ||
		m.Delta == nil && m.MType == models.Counter {
		return errors.New("value is undefined")
	}
	switch m.MType {
	case models.Counter:
		repo.counterMu.Lock()
		defer repo.counterMu.Unlock()
		repo.counterBuf[m.ID] += *m.Delta

	case models.Gauge:
		repo.gaugeMu.Lock()
		defer repo.gaugeMu.Unlock()
		repo.gaugeBuf[m.ID] = *m.Value

	default:
		return errors.New("wrong type")
	}
	return nil
}

func (repo *InMemMetricsRepository) GetAll(_ context.Context) []models.Metrics {
	var metrics []models.Metrics

	repo.counterMu.Lock()
	defer repo.counterMu.Unlock()
	for cName, cValue := range repo.counterBuf {
		metrics = append(metrics, models.Metrics{ID: cName, MType: models.Counter, Delta: &cValue})
	}
	repo.gaugeMu.Lock()
	defer repo.gaugeMu.Unlock()
	for gName, gValue := range repo.gaugeBuf {
		metrics = append(metrics, models.Metrics{ID: gName, MType: models.Gauge, Value: &gValue})
	}

	return metrics
}

func (repo *InMemMetricsRepository) SaveUpdatePlural(ctx context.Context, metrics []models.Metrics) error {
	repo.counterMu.Lock()
	defer repo.counterMu.Unlock()
	repo.gaugeMu.Lock()
	defer repo.gaugeMu.Unlock()

	for _, m := range metrics {
		if m.MType == models.Counter {
			ctrVal, ok := repo.counterBuf[m.ID]
			if ok {
				ctrVal += *m.Delta
				m.Delta = &ctrVal
			}

			repo.counterBuf[m.ID] = *m.Delta
		} else {
			repo.gaugeBuf[m.ID] = *m.Value
		}
	}
	return nil
}

func (repo *InMemMetricsRepository) Delete(_ context.Context, m *models.Metrics) error {
	switch m.MType {
	case models.Counter:
		repo.counterMu.Lock()
		defer repo.counterMu.Unlock()
		delete(repo.counterBuf, m.ID)
		return nil
	case models.Gauge:
		repo.gaugeMu.Lock()
		defer repo.gaugeMu.Unlock()
		delete(repo.gaugeBuf, m.ID)
		return nil
	}
	return errors.New("wrong type")
}

func (repo *InMemMetricsRepository) Pop(_ context.Context, mType, name string) (*models.Metrics, bool) {
	switch mType {
	case models.Counter:
		repo.counterMu.Lock()
		defer repo.counterMu.Unlock()

		value, ok := repo.counterBuf[name]
		if ok {
			delete(repo.counterBuf, name)
			return &models.Metrics{ID: name, MType: models.Counter, Delta: &value}, ok
		}
	case models.Gauge:
		repo.gaugeMu.Lock()
		defer repo.gaugeMu.Unlock()

		value, ok := repo.gaugeBuf[name]
		if ok {
			delete(repo.gaugeBuf, name)
			return &models.Metrics{ID: name, MType: models.Gauge, Value: &value}, ok
		}
	}
	return nil, false
}
