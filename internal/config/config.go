package config

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/HappyFatPug/go-course-metrics/pkg/flags"
	"github.com/caarlos0/env/v6"
)

type DBConfig struct {
	DatabaseDSN string `env:"DATABASE_DSN"`
}

type StoreConfig struct {
	StoreInterval   int64  `env:"STORE_INTERVAL"`
	FileStoragePath string `env:"FILE_STORAGE_PATH"`
	Restore         bool   `env:"RESTORE"`
}

type ServerConfig struct {
	NetAddr   flags.NetAddress `env:"ADDRESS"`
	StoreCfg  *StoreConfig
	DBCfg     *DBConfig
	SecretKey string `env:"KEY"`
	Debug     bool
}

func GetServerConfig() *ServerConfig {
	config := ServerConfig{
		NetAddr: flags.NetAddress{
			Host: "localhost",
			Port: 8080,
		},
		StoreCfg: &StoreConfig{},
		DBCfg:    &DBConfig{},
	}
	flag.BoolVar(&config.Debug, "debug", false, "Debug mode")
	flag.Var(&config.NetAddr, "a", "Net address host:port")
	flag.Int64Var(&config.StoreCfg.StoreInterval, "i", 300, "Store interval")
	flag.StringVar(&config.StoreCfg.FileStoragePath, "f", "./dump.json", "File storeage path")
	flag.BoolVar(&config.StoreCfg.Restore, "r", false, "Restore from store file")
	flag.StringVar(&config.DBCfg.DatabaseDSN, "d", "", "DB connect string")
	flag.StringVar(&config.SecretKey, "k", "", "Secret key")

	// parse cli arguments
	flag.Parse()

	// parse env variables
	err := env.Parse(&config)
	if err != nil {
		log.Fatal(err)
	}

	if config.DBCfg.DatabaseDSN != "" {
		config.StoreCfg = &StoreConfig{}
	}

	return &config
}

type AgentClientConfig struct {
	Scheme    string
	NetAddr   flags.NetAddress `env:"ADDRESS"`
	UseGzip   bool
	SecretKey string `env:"KEY"`
}

type AgentConfig struct {
	ClientConfig   *AgentClientConfig
	ReportInterval int64 `env:"REPORT_INTERVAL"`
	PollInterval   int64 `env:"POLL_INTERVAL"`
	RateLimit      int64 `env:"RATE_LIMIT"`
	Debug          bool
}

func GetAgentConfig() *AgentConfig {
	clientConfig := AgentClientConfig{
		Scheme: "http",
		NetAddr: flags.NetAddress{
			Host: "localhost",
			Port: 8080,
		},
	}
	config := AgentConfig{
		ClientConfig: &clientConfig,
	}

	flag.BoolVar(&config.Debug, "debug", false, "Debug mode")
	flag.BoolVar(&clientConfig.UseGzip, "gzip", true, "Gzip mode")
	flag.Var(&clientConfig.NetAddr, "a", "Net address host:port")
	flag.Int64Var(&config.PollInterval, "p", 2, "Poll interval in sec")
	flag.Int64Var(&config.ReportInterval, "r", 10, "Report interval in sec")
	flag.StringVar(&clientConfig.SecretKey, "k", "", "Secret key")
	flag.Int64Var(&config.RateLimit, "l", 2, "Rate limit")

	// parse cli arguments
	flag.Parse()

	// parse env variables
	err := env.Parse(&config)
	if err != nil {
		log.Fatal(err)
	}

	validate(&config)

	return &config
}

func validate(c *AgentConfig) {
	if c.RateLimit < 1 {
		fmt.Fprintf(os.Stderr, "invalid value %d for flag -l: should be >= 1\n", c.RateLimit)
		os.Exit(2)
	}
}
