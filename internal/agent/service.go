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
	"time"

	models "github.com/HappyFatPug/go-course-metrics/internal/model"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
	"golang.org/x/sync/errgroup"
)

type MetricsRepository interface {
	Find(ctx context.Context, mType, name string) (*models.Metrics, bool)
	SaveUpdate(ctx context.Context, m *models.Metrics) error
	Delete(ctx context.Context, m *models.Metrics) error
	GetAll(ctx context.Context) []models.Metrics
}

type AgentService struct {
	repo                 MetricsRepository
	client               *Client
	rateLimit            int64
	memStatNamesToUpdate string
	logger               *slog.Logger
}

func NewAgentService(repo MetricsRepository, client *Client, rateLimit int64, logger *slog.Logger) *AgentService {
	return &AgentService{
		repo:      repo,
		client:    client,
		rateLimit: rateLimit,
		memStatNamesToUpdate: `Alloc BuckHashSys Frees GCCPUFraction GCSys HeapAlloc HeapIdle 
		HeapInuse HeapObjects HeapReleased HeapSys LastGC Lookups MCacheInuse MCacheSys 
		MSpanInuse MSpanSys Mallocs NextGC NumForcedGC NumGC OtherSys PauseTotalNs StackInuse 
		StackSys Sys TotalAlloc`,
		logger: logger,
	}
}

func (s *AgentService) incCounter(ctx context.Context, name string, delta int64) error {
	metric := &models.Metrics{
		MType: models.Counter,
		ID:    name,
		Delta: &delta,
	}
	return s.repo.SaveUpdate(ctx, metric)
}

func (s *AgentService) resetCounter(ctx context.Context, name string) error {
	return s.repo.Delete(ctx, &models.Metrics{ID: name, MType: models.Counter})
}

func (s *AgentService) saveGauge(ctx context.Context, name string, value float64) error {
	return s.repo.SaveUpdate(ctx, &models.Metrics{ID: name, MType: models.Gauge, Value: &value})
}

func (s *AgentService) UpdateAll(ctx context.Context) {
	g, ctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return s.updateMemStatMetrics(ctx)
	})
	g.Go(func() error {
		return s.incCounter(ctx, "PollCount", 1)
	})
	g.Go(func() error {
		return s.saveGauge(ctx, "RandomValue", rand.Float64())
	})
	g.Go(func() error {
		return s.UpdateGoPSUtilMetrics(ctx)
	})

	if err := g.Wait(); err != nil {
		s.logger.Error(err.Error())
	}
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

func (s *AgentService) UpdateGoPSUtilMetrics(ctx context.Context) error {
	g, ctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		v, err := mem.VirtualMemoryWithContext(ctx)
		if err != nil {
			return err
		}
		err = s.saveGauge(ctx, "TotalMemory", float64(v.Total))
		if err != nil {
			return err
		}
		return s.saveGauge(ctx, "FreeMemory", float64(v.Free))
	})

	g.Go(func() error {
		loadAvg, err := cpu.PercentWithContext(ctx, 1*time.Second, true)
		if err != nil {
			return err
		}
		for n, nCPUutilization := range loadAvg {
			err := s.saveGauge(ctx, fmt.Sprintf("CPUutilization%d", n+1), nCPUutilization)
			if err != nil {
				return err
			}
		}
		return nil
	})

	return g.Wait()
}

func (s *AgentService) jobWithSemaphoreContext(ctx context.Context, sem chan struct{},
	work func() error) func() error {

	return func() error {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			s.logger.Warn("worker finished by context")
			return ctx.Err()
		}

		err := work()

		select {
		case <-sem:
		case <-ctx.Done():
			s.logger.Warn("worker finished by context")
			return errors.Join(err, ctx.Err())
		}

		return err
	}
}

func (s *AgentService) SendAll(ctx context.Context) {
	g, ctx := errgroup.WithContext(ctx)

	semaphore := make(chan struct{}, s.rateLimit)
	defer close(semaphore)

	g.Go(s.jobWithSemaphoreContext(ctx, semaphore, func() error {
		return s.SendMemStatMetrics(ctx)
	}))
	g.Go(s.jobWithSemaphoreContext(ctx, semaphore, func() error {
		return s.SendPSUtilMetrics(ctx)
	}))
	g.Go(s.jobWithSemaphoreContext(ctx, semaphore, func() error {
		return s.sendMetrics(ctx, models.Gauge, "RandomValue")
	}))
	g.Go(s.jobWithSemaphoreContext(ctx, semaphore, func() error {
		err := s.sendMetrics(ctx, models.Counter, "PollCount")
		if err != nil {
			return err
		}
		return s.resetCounter(ctx, "PollCount")
	}))

	if err := g.Wait(); err != nil {
		s.logger.Error("send metrics failed", slog.String("msg", err.Error()))
	}
}

func (s *AgentService) SendMemStatMetrics(ctx context.Context) error {
	return s.sendMetricsPlural(ctx, strings.Fields(s.memStatNamesToUpdate))
}

func (s *AgentService) SendPSUtilMetrics(ctx context.Context) error {
	metricNames := []string{"TotalMemory", "FreeMemory"}
	for n := range runtime.NumCPU() {
		metricNames = append(metricNames, fmt.Sprintf("CPUutilization%d", n+1))
	}
	return s.sendMetricsPlural(ctx, metricNames)
}

func (s *AgentService) sendMetricsPlural(ctx context.Context, gaugeMetricNames []string) error {
	metrics, err := s.getMetrics(ctx, models.Gauge, gaugeMetricNames)
	if err != nil {
		return err
	}

	if len(metrics) > 0 {
		return s.client.postMetricsPlural(ctx, metrics)
	} else {
		return errors.New("no metrics to send")
	}
}

func (s *AgentService) getMetrics(ctx context.Context, mType string, mNames []string) ([]models.Metrics, error) {
	metrics := make([]models.Metrics, 0, len(mNames))

	for _, mName := range mNames {
		m, ok := s.readMetrics(ctx, mType, mName)
		if ok {
			metrics = append(metrics, *m)
		} else {
			s.logger.Warn("read metric failed", slog.String("ID", mName), slog.String("mType", mType))
		}
	}

	if len(mNames) == 0 || len(metrics) > 0 {
		return metrics, nil
	} else {
		return nil, errors.New("no metrics found")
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
