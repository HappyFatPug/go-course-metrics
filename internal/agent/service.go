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
	repo                      MetricsRepository
	client                    *Client
	rateLimit                 int64
	memStatNamesToUpdate      string
	cpuUtilizationMetricNames []string
	logger                    *slog.Logger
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
	err := s.repo.SaveUpdate(ctx, metric)
	if err == nil {
		s.logger.Debug("counter increased", slog.String("ID", name), slog.Int64("delta", delta))
	}
	return err
}

func (s *AgentService) resetCounter(ctx context.Context, name string) error {
	err := s.repo.Delete(ctx, &models.Metrics{ID: name, MType: models.Counter})
	if err == nil {
		s.logger.Debug("counter reset", slog.String("ID", name))
	}
	return err
}

func (s *AgentService) saveGauge(ctx context.Context, name string, value float64) error {
	err := s.repo.SaveUpdate(ctx, &models.Metrics{ID: name, MType: models.Gauge, Value: &value})
	if err == nil {
		s.logger.Debug("gauge saved", slog.String("ID", name), slog.Float64("value", value))
	}
	return err
}

func (s *AgentService) UpdateAllJob(ctx context.Context) {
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

		saveNames := s.cpuUtilizationMetricNames == nil

		for n, nCPUutilization := range loadAvg {
			metricName := fmt.Sprintf("CPUutilization%d", n+1)
			err := s.saveGauge(ctx, metricName, nCPUutilization)
			if err != nil {
				return err
			}

			if saveNames {
				s.cpuUtilizationMetricNames = append(s.cpuUtilizationMetricNames, metricName)
			}
		}
		return nil
	})

	return g.Wait()
}

func (s *AgentService) getMemStatMetrics(ctx context.Context) ([]models.Metrics, error) {
	return s.getMetrics(ctx, models.Gauge, strings.Fields(s.memStatNamesToUpdate))
}

func (s *AgentService) getPSUtilMetrics(ctx context.Context) ([]models.Metrics, error) {
	metricNames := []string{"TotalMemory", "FreeMemory"}
	for _, mName := range s.cpuUtilizationMetricNames {
		metricNames = append(metricNames, mName)
	}
	return s.getMetrics(ctx, models.Gauge, metricNames)
}

func (s *AgentService) getCustomMetrics(ctx context.Context) ([]models.Metrics, error) {
	var metrics []models.Metrics

	m, ok := s.readMetrics(ctx, models.Gauge, "RandomValue")
	if !ok {
		return nil, fmt.Errorf("cannot read metrics %s %s", models.Gauge, "RandomValue")
	} else {
		metrics = append(metrics, *m)
	}

	return metrics, nil
}

func (s *AgentService) getAllMetrics(ctx context.Context) ([]models.Metrics, error) {
	metrics, err := s.getMemStatMetrics(ctx)
	if err != nil {
		return nil, err
	}

	if psUtilMetrics, err := s.getPSUtilMetrics(ctx); err != nil {
		return nil, err
	} else {
		metrics = append(metrics, psUtilMetrics...)
	}

	if customMetrics, err := s.getCustomMetrics(ctx); err != nil {
		return nil, err
	} else {
		metrics = append(metrics, customMetrics...)
	}

	return metrics, err
}

func (s *AgentService) SendAllJob(ctx context.Context) {
	err := s.sendAll(ctx)
	if err != nil {
		s.logger.Warn("SendAll job failed", slog.String("msg", err.Error()))
	}
}

func (s *AgentService) sendAll(ctx context.Context) error {
	metrics, err := s.getAllMetrics(ctx)
	if err != nil {
		return err
	}

	pollCount, ok := s.readMetrics(ctx, models.Counter, "PollCount")
	if !ok {
		return fmt.Errorf("cannot read metrics %s %s", models.Counter, "PollCount")
	} else {
		metrics = append(metrics, *pollCount)
	}

	oldPollCount := *pollCount.Delta

	// reset counter before send - other workers will no resend same data
	if err := s.resetCounter(ctx, "PollCount"); err != nil {
		return err
	}

	err = s.sendMetricsPlural(ctx, metrics)
	if err != nil {
		return errors.Join(err, s.incCounter(ctx, "PollCount", oldPollCount))
	}
	return nil
}

func (s *AgentService) sendMetricsPlural(ctx context.Context, metrics []models.Metrics) error {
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

func (s *AgentService) readMetrics(ctx context.Context, mType string, name string) (*models.Metrics, bool) {
	return s.repo.Find(ctx, mType, name)
}
