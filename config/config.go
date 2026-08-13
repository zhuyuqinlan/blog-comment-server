package config

import (
	"encoding/json"
	"os"
)

type Config struct {
	Port      int        `json:"port"`
	DBPath    string     `json:"db_path"`
	RateLimit RateLimit  `json:"rate_limit"`
	Captcha   CaptchaCfg `json:"captcha"`
	CORS      CORSCfg    `json:"cors"`
}

type RateLimit struct {
	Enabled   bool `json:"enabled"`
	PerMinute int  `json:"per_minute"`
}

type CaptchaCfg struct {
	Length        int `json:"length"`
	ExpireSeconds int  `json:"expire_seconds"`
}

type CORSCfg struct {
	AllowedOrigins []string `json:"allowed_origins"`
}

func Default() *Config {
	return &Config{
		Port:     8812,
		DBPath:   "./data/blog.db",
		RateLimit: RateLimit{
			Enabled:   true,
			PerMinute: 3,
		},
		Captcha: CaptchaCfg{
			Length:        4,
			ExpireSeconds: 300,
		},
		CORS: CORSCfg{
			AllowedOrigins: []string{"*"},
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := Default()

	if path == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) Save(path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
