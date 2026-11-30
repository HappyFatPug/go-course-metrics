package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"reflect"
	"runtime"
	"strings"

	models "github.com/HappyFatPug/go-course-metrics/internal/model"
	"golang.org/x/sync/errgroup"
)

type MetricsRepository interface {
	Find(ctx context.Context, mType, name string) (*models.Metrics, bool)
	Save(ctx context.Context, m *models.Metrics) error
	GetAll(ctx context.Context) []models.Metrics
}

type AgentService struct {
	repo                 MetricsRepository
	client               *Client
	memStatNamesToUpdate string
	logger               *slog.Logger
}

func NewAgentService(repo MetricsRepository, client *Client, logger *slog.Logger) *AgentService {
	return &AgentService{
		repo:   repo,
		client: client,
		memStatNamesToUpdate: `Alloc BuckHashSys Frees GCCPUFraction GCSys HeapAlloc HeapIdle 
		HeapInuse HeapObjects HeapReleased HeapSys LastGC Lookups MCacheInuse MCacheSys 
		MSpanInuse MSpanSys Mallocs NextGC NumForcedGC NumGC OtherSys PauseTotalNs StackInuse 
		StackSys Sys TotalAlloc`,
		logger: logger,
	}
}

func (s *AgentService) saveCounter(ctx context.Context, name string, value int64) error {
	fvalue := float64(value)
	return s.repo.Save(ctx, &models.Metrics{ID: name, MType: models.Counter, Value: &fvalue})
}

func (s *AgentService) saveGauge(ctx context.Context, name string, value float64) error {
	return s.repo.Save(ctx, &models.Metrics{ID: name, MType: models.Gauge, Value: &value})
}

func (s *AgentService) UpdateAll(ctx context.Context) {
	if err := s.updateMemStatMetrics(ctx); err != nil {
		s.logger.Error(err.Error())
	}

	err := s.incCounter(ctx, "PollCount")
	if err != nil {
		s.logger.Error(err.Error())
	}
	err = s.saveGauge(ctx, "RandomValue", rand.Float64())
	if err != nil {
		s.logger.Error(err.Error())
	}
}

func (s *AgentService) incCounter(ctx context.Context, name string) error {
	metric, ok := s.readMetrics(ctx, models.Counter, name)
	if !ok {
		val := int64(0)
		metric = &models.Metrics{
			MType: models.Counter,
			ID:    name,
			Delta: &val,
		}
	}

	*metric.Delta += 1

	return s.saveMetrics(ctx, metric)
}

func (s *AgentService) updateMemStatMetrics(ctx context.Context) error {
	var memStat runtime.MemStats
	runtime.ReadMemStats(&memStat)

	val := reflect.ValueOf(memStat)

	for _, fieldName := range strings.Fields(s.memStatNamesToUpdate) {
		field := val.FieldByName(fieldName)
		if !field.IsValid() {
			return fmt.Errorf("failed to read mem stat field: %s", fieldName)
		}

		var value float64

		switch field.Kind() {
		case reflect.Float64, reflect.Float32:
			value = field.Float()
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			value = float64(field.Uint())
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			value = float64(field.Int())
		}
		err := s.saveGauge(ctx, fieldName, value)
		if err != nil {
			return err
		}
		s.logger.Debug("MemStat gauge saved", slog.String("ID", fieldName), slog.Float64("value", value))
	}

	return nil
}

func (s *AgentService) SendAll(ctx context.Context) {
	g, ctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return s.SendMemStatMetrics(ctx)
	})
	g.Go(func() error {
		return s.sendMetrics(ctx, models.Gauge, "RandomValue")
	})
	g.Go(func() error {
		return s.sendMetrics(ctx, models.Counter, "PollCount")
	})
	if err := g.Wait(); err != nil {
		s.logger.Error("send metrics failed", slog.String("msg", err.Error()))
	}
}

func (s *AgentService) SendMemStatMetrics(ctx context.Context) error {
	metrics := make([]models.Metrics, 0)

	for _, mName := range strings.Fields(s.memStatNamesToUpdate) {
		m, ok := s.readMetrics(ctx, models.Gauge, mName)
		if ok {
			metrics = append(metrics, *m)
		} else {
			s.logger.Warn("read metric failed", slog.String("ID", mName))
		}
	}

	if len(metrics) > 0 {
		return s.client.postMetricsPlural(ctx, metrics)
	} else {
		return errors.New("no metrics to send")
	}
}

func (s *AgentService) sendMetrics(ctx context.Context, mType, name string) error {
	m, ok := s.readMetrics(ctx, mType, name)
	if !ok {
		s.logger.Warn("Cannot read metrics", slog.String("ID", name))
		return fmt.Errorf("cannot read metrics %s %s", mType, name)
	}
	_, err := s.client.postMetrics(ctx, m)
	return err
}

func (s *AgentService) readMetrics(ctx context.Context, mType string, name string) (*models.Metrics, bool) {
	return s.repo.Find(ctx, mType, name)
}

func (s *AgentService) saveMetrics(ctx context.Context, m *models.Metrics) error {
	return s.repo.Save(ctx, m)
}
