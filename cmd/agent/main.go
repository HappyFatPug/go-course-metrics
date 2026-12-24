package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/HappyFatPug/go-course-metrics/internal/agent"
	"github.com/HappyFatPug/go-course-metrics/internal/config"
)

func main() {
	config := config.GetAgentConfig()
	app := agent.ConfigureTestApp(config)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		app.Logger.Info("Poller started", slog.String("period", app.PollInterval.String()))
		timerJob(ctx, app.PollInterval, 1, app.Service.UpdateAllJob, app.Logger, "poller")
		app.Logger.Info("Poller stopped")
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		app.Logger.Info("Sender started", slog.String("period", app.ReportInterval.String()))
		timerJob(ctx, app.ReportInterval, int(config.RateLimit), app.Service.SendAllJob, app.Logger, "sender")
		app.Logger.Info("Sender stopped")
	}()

	<-ctx.Done()
	app.Logger.Warn("Shutdown signal received...")
	wg.Wait()
	app.Logger.Warn("Service stopped")
}

func timerJob(ctx context.Context, interval time.Duration, poolSize int, fun func(context.Context),
	logger *slog.Logger, jobName string) {

	inputCh := generator(ctx, interval, logger, jobName)
	workerCtx, workerCancel := context.WithCancel(context.Background())

	var wg sync.WaitGroup
	wg.Add(poolSize)

	for workerNum := range poolSize {
		go func() {
			defer wg.Done()

			for {
				select {
				case <-workerCtx.Done():
					logger.Debug("stopped by context", slog.Int("worker", workerNum), slog.String("jobName", jobName),
						slog.String("msg", workerCtx.Err().Error()))
					return

				case <-inputCh:
					logger.Debug("job received", slog.Int("worker", workerNum), slog.String("jobName", jobName))
					fun(workerCtx)
				}
			}
		}()
		logger.Debug("started", slog.Int("worker", workerNum))
	}

	logger.Debug("start processing", slog.Int("poolSize", poolSize), slog.String("jobName", jobName))

	<-ctx.Done()

	logger.Warn("Shutdown signal received...", slog.String("jobName", jobName))
	workerCancel()

	wg.Wait()
}

func generator(ctx context.Context, interval time.Duration, logger *slog.Logger, jobName string) chan struct{} {
	inputCh := make(chan struct{})

	ticker := time.NewTicker(interval)

	logger.Debug("generator started", slog.Duration("interval", interval), slog.String("jobName", jobName))

	go func() {
		defer close(inputCh)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				select {
				case inputCh <- struct{}{}:
					logger.Debug("generator job produced", slog.String("jobName", jobName))
				case <-ctx.Done():
					logger.Debug("generator stopped by context while worker waiting",
						slog.String("msg", ctx.Err().Error()), slog.String("jobName", jobName))

					return
				}
			case <-ctx.Done():
				logger.Debug("generator stopped by context", slog.String("msg", ctx.Err().Error()),
					slog.String("jobName", jobName))
				return
			}
		}
	}()

	return inputCh
}
