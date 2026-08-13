package config

import (
	"encoding/json"
	"os"
)

type Config struct {
	Port      int        `json:"port"`
	DBPath    string     `json:"db_path"`
	AdminToken string    `json:"admin_token"`
	RateLimit  RateLimit  `json:"rate_limit"`
	Captcha    CaptchaCfg `json:"captcha"`
	CORS       CORSCfg   `json:"cors"`
}

type RateLimit struct {
	Enabled   bool `json:"enabled"`
	PerMinute int  `json:"per_minute"`
}

type CaptchaCfg struct {
	Length        int `json:"length"`
	ExpireSeconds int `json:"expire_seconds"`
}

type CORSCfg struct {
	AllowedOrigins []string `json:"allowed_origins"`
}

func Default() *Config {
	return &Config{
		Port:       8812,
		DBPath:     "./data/blog.db",
		AdminToken: "change-me-to-a-random-secret",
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
			return cfg, nil // 不存在则使用默认配置
		}
		return nil, err
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Save 保存配置文件（首次运行时生成默认配置）
func (c *Config) Save(path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
