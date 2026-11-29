package app

import (
	"context"
	"log/slog"

	"github.com/HappyFatPug/go-course-metrics/internal/config"
	"github.com/HappyFatPug/go-course-metrics/internal/database"
	"github.com/HappyFatPug/go-course-metrics/internal/logger"
	models "github.com/HappyFatPug/go-course-metrics/internal/model"
	"github.com/HappyFatPug/go-course-metrics/internal/repository"
	"github.com/HappyFatPug/go-course-metrics/internal/service"
	"github.com/HappyFatPug/go-course-metrics/internal/store"
)

type App struct {
	Debug      bool
	Service    *service.MetricsService
	Repository *repository.StorableMetricsRepository
	DB         *database.DB
	Logger     *slog.Logger
}

type Repository interface {
	Find(ctx context.Context, mType, name string) (*models.Metrics, bool)
	Save(context.Context, *models.Metrics) error
	GetAll(context.Context) []models.Metrics
	SaveUpdatePlural(context.Context, []models.Metrics) error
}

func ConfigureApp(debug bool, storeCfg *config.StoreConfig, dbCfg *config.DbConfig) (*App, error) {
	var lLevel slog.Leveler = slog.LevelInfo
	if debug {
		lLevel = slog.LevelDebug
	}
	logger := logger.ConfigureLogger(lLevel)

	// memRepo := repository.NewInMemMetricsRepository()
	store := store.NewMetricsStore(storeCfg.FileStoragePath, logger)

	var repo Repository

	var db *database.DB
	if dbCfg.DatabaseDSN != "" {
		var err error
		db, err = database.NewDB(dbCfg.DatabaseDSN, logger)
		if err != nil {
			return nil, err
		}

		repo = repository.NewPostgresMetricRepository(db, logger)
	} else {
		repo = repository.NewInMemMetricsRepository()
	}

	rep, err := repository.NewStorableMetricsRepository(
		repo,
		store,
		storeCfg,
	)
	if err != nil {
		return nil, err
	}

	return &App{
		Debug:      debug,
		Service:    service.NewMetricsService(rep, logger),
		Repository: rep,
		DB:         db,
		Logger:     logger,
	}, nil
}
