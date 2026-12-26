package agent

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

func TimerJob(ctx context.Context, interval time.Duration, poolSize int, fun func(context.Context),
	logger *slog.Logger, jobName string) {

	inputCh := generator(ctx, interval, logger, jobName)
	workerCtx, workerCancel := context.WithCancel(ctx)

	var wg sync.WaitGroup
	wg.Add(poolSize)

	for workerNum := range max(1, poolSize) {
		go func() {
			defer wg.Done()

			for {
				select {
				case <-workerCtx.Done():
					logger.Debug("stopped by context", slog.Int("worker", workerNum), slog.String("jobName", jobName),
						slog.String("msg", workerCtx.Err().Error()))
					return

				case _, ok := <-inputCh:
					if !ok {
						logger.Debug("stop, no more jobs to process", slog.Int("worker", workerNum),
							slog.String("jobName", jobName))
						return
					}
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
