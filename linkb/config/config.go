package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Configuration struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Upstream UpstreamConfig `yaml:"upstream"`
}

type ServerConfig struct {
	ListenAddr string `yaml:"listenaddr"`
	Port       string `yaml:"port"`
}

type DatabaseConfig struct {
	Path string `yaml:"path"`
}

type UpstreamConfig struct {
	URL     string `yaml:"url"`
	Timeout int    `yaml:"timeout"` // timeout in seconds
}

func Load(path string) (*Configuration, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var conf Configuration
	if err := yaml.Unmarshal(data, &conf); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	if conf.Server.ListenAddr == "" {
		conf.Server.ListenAddr = ""
	}
	if conf.Server.Port == "" {
		conf.Server.Port = "8081"
	}
	if conf.Database.Path == "" {
		conf.Database.Path = "linkb.db"
	}
	if conf.Upstream.Timeout == 0 {
		conf.Upstream.Timeout = 30
	}

	return &conf, nil
}
