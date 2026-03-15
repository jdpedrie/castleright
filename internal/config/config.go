package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Stockfish StockfishConfig `yaml:"stockfish"`
	Temporal  TemporalConfig  `yaml:"temporal"`
	API       APIConfig       `yaml:"api"`
	Database  DatabaseConfig  `yaml:"database"`
	Claude    ClaudeConfig    `yaml:"claude"`
}

type StockfishConfig struct {
	Path     string `yaml:"path"`
	Depth    int    `yaml:"depth"`
	MultiPV  int    `yaml:"multi_pv"`
	Threads  int    `yaml:"threads"`
	HashMB   int    `yaml:"hash_mb"`
}

type TemporalConfig struct {
	Address   string `yaml:"address"`
	Namespace string `yaml:"namespace"`
	TaskQueue string `yaml:"task_queue"`
}

type APIConfig struct {
	Address string `yaml:"address"`
}

type DatabaseConfig struct {
	Path string `yaml:"path"`
}

type ClaudeConfig struct {
	Model    string `yaml:"model"`
	MaxTurns int    `yaml:"max_turns"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	cfg := &Config{
		Stockfish: StockfishConfig{
			Path:    "stockfish",
			Depth:   15,
			MultiPV: 5,
			Threads: 2,
			HashMB:  128,
		},
		Temporal: TemporalConfig{
			Address:   "localhost:7233",
			Namespace: "default",
			TaskQueue: "chess-coach",
		},
		API: APIConfig{
			Address: ":8080",
		},
		Database: DatabaseConfig{
			Path: "chess.db",
		},
		Claude: ClaudeConfig{
			Model:    "sonnet",
			MaxTurns: 10,
		},
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	return cfg, nil
}
