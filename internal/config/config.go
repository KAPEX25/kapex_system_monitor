package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port             string
	ProjectID        string
	APIToken         string
	AllowInsecure    bool
	SampleInterval   time.Duration
	TargetContainers []string
	TargetProject    string
	TargetServices   []string
	DockerSocket     string
	HostRoot         string
}

func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

func LoadFrom(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:           value(getenv, "PORT", "8099"),
		ProjectID:      value(getenv, "PROJECT_ID", "default"),
		APIToken:       strings.TrimSpace(getenv("API_TOKEN")),
		DockerSocket:   value(getenv, "DOCKER_SOCKET", "/var/run/docker.sock"),
		HostRoot:       strings.TrimRight(strings.TrimSpace(getenv("HOST_ROOT")), "/"),
		SampleInterval: 2 * time.Second,
	}
	if n, err := strconv.Atoi(cfg.Port); err != nil || n < 1 || n > 65535 {
		return Config{}, fmt.Errorf("PORT must be an integer between 1 and 65535")
	}
	interval := strings.TrimSpace(getenv("SAMPLE_INTERVAL"))
	if interval != "" {
		d, err := time.ParseDuration(interval)
		if err != nil || d < time.Second || d > time.Minute {
			return Config{}, fmt.Errorf("SAMPLE_INTERVAL must be between 1s and 1m")
		}
		cfg.SampleInterval = d
	}
	insecure, err := strconv.ParseBool(value(getenv, "ALLOW_INSECURE", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("ALLOW_INSECURE must be true or false")
	}
	cfg.AllowInsecure = insecure
	if cfg.APIToken == "" && !cfg.AllowInsecure {
		return Config{}, fmt.Errorf("API_TOKEN is required unless ALLOW_INSECURE=true is explicitly set")
	}
	if strings.ContainsAny(cfg.ProjectID, "\r\n") || strings.TrimSpace(cfg.ProjectID) == "" {
		return Config{}, fmt.Errorf("PROJECT_ID must be a non-empty single-line value")
	}
	cfg.TargetContainers = csv(getenv("TARGET_CONTAINERS"))
	cfg.TargetProject = strings.TrimSpace(getenv("TARGET_PROJECT"))
	cfg.TargetServices = csv(getenv("TARGET_SERVICES"))
	if len(cfg.TargetContainers) == 0 && cfg.TargetProject == "" {
		return Config{}, fmt.Errorf("set TARGET_CONTAINERS or TARGET_PROJECT to explicitly select containers")
	}
	if len(cfg.TargetServices) > 0 && cfg.TargetProject == "" {
		return Config{}, fmt.Errorf("TARGET_SERVICES requires TARGET_PROJECT")
	}
	if cfg.TargetProject != "" && strings.ContainsAny(cfg.TargetProject, "\r\n") {
		return Config{}, fmt.Errorf("TARGET_PROJECT must be a single-line value")
	}
	return cfg, nil
}

func value(getenv func(string) string, key, fallback string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	return fallback
}

func csv(raw string) []string {
	var values []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			values = append(values, item)
		}
	}
	return values
}
