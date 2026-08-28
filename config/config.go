package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server ServerConfig `yaml:"server"`
	Queue  QueueConfig  `yaml:"queue"`
	Sites  []SiteConfig `yaml:"sites"`
	Auth   AuthConfig   `yaml:"auth"`
	AI     AIConfig     `yaml:"ai"`
}

type AuthConfig struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type ServerConfig struct {
	Port int `yaml:"port"`
}

type QueueConfig struct {
	IntervalMinutes int `yaml:"interval_minutes"`
}

type SiteConfig struct {
	Key         string `yaml:"key"`
	Name        string `yaml:"name"`
	URL         string `yaml:"url"`
	Username    string `yaml:"username"`
	AppPassword string `yaml:"app_password"`
}

type AIConfig struct {
	OpenAIAPIKey        string `yaml:"openai_api_key"`
	OpenAIModel         string `yaml:"openai_model"`
	ClaudeAPIKey        string `yaml:"claude_api_key"`
	ClaudeModel         string `yaml:"claude_model"`
	DefaultVendor       string `yaml:"default_vendor"`
	DefaultLanguage     string `yaml:"default_language"`
	GDocsCredentialsFile string `yaml:"gdocs_credentials_file"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Queue.IntervalMinutes == 0 {
		cfg.Queue.IntervalMinutes = 120
	}
	if cfg.Auth.Username == "" {
		cfg.Auth.Username = "admin"
	}
	if cfg.Auth.Password == "" {
		cfg.Auth.Password = "admin"
	}
	return &cfg, nil
}

func (c *Config) FindSite(key string) (*SiteConfig, bool) {
	for i := range c.Sites {
		if c.Sites[i].Key == key {
			return &c.Sites[i], true
		}
	}
	return nil, false
}
