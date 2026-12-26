package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/HappyFatPug/go-course-metrics/internal/agent"
	"github.com/HappyFatPug/go-course-metrics/internal/config"
)

func main() {
	config := config.GetAgentConfig()
	app := agent.ConfigureApp(config)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		app.Logger.Info("Poller started", slog.String("period", app.PollInterval.String()))
		agent.TimerJob(ctx, app.PollInterval, 1, app.Service.UpdateAllJob, app.Logger, "poller")
		app.Logger.Info("Poller stopped")
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		app.Logger.Info("Sender started", slog.String("period", app.ReportInterval.String()))
		agent.TimerJob(ctx, app.ReportInterval, int(config.RateLimit), app.Service.SendAllJob, app.Logger, "sender")
		app.Logger.Info("Sender stopped")
	}()

	<-ctx.Done()
	app.Logger.Warn("Shutdown signal received...")
	wg.Wait()
	app.Logger.Warn("Service stopped")
}
