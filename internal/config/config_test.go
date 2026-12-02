package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadFromRequiresSecureTokenAndTargets(t *testing.T) {
	env := map[string]string{"API_TOKEN": "secret", "TARGET_PROJECT": "shop"}
	cfg, err := LoadFrom(func(key string) string { return env[key] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "8099" || cfg.SampleInterval != 2*time.Second || cfg.TargetProject != "shop" {
		t.Fatalf("unexpected defaults/config: %+v", cfg)
	}

	delete(env, "TARGET_PROJECT")
	_, err = LoadFrom(func(key string) string { return env[key] })
	if err == nil || !strings.Contains(err.Error(), "TARGET_CONTAINERS") {
		t.Fatalf("expected explicit target validation error, got %v", err)
	}
}

func TestLoadFromRejectsInvalidSettings(t *testing.T) {
	tests := []map[string]string{
		{"TARGET_PROJECT": "shop"},
		{"API_TOKEN": "secret", "TARGET_PROJECT": "shop", "PORT": "70000"},
		{"API_TOKEN": "secret", "TARGET_PROJECT": "shop", "SAMPLE_INTERVAL": "250ms"},
		{"API_TOKEN": "secret", "TARGET_PROJECT": "shop", "ALLOW_INSECURE": "sometimes"},
	}
	for _, env := range tests {
		_, err := LoadFrom(func(key string) string { return env[key] })
		if err == nil {
			t.Errorf("expected invalid configuration to fail: %#v", env)
		}
	}
}

func TestLoadFromAllowsExplicitDevelopmentMode(t *testing.T) {
	env := map[string]string{"ALLOW_INSECURE": "true", "TARGET_CONTAINERS": "web, db"}
	cfg, err := LoadFrom(func(key string) string { return env[key] })
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.TargetContainers) != 2 || cfg.TargetContainers[1] != "db" {
		t.Fatalf("unexpected target list: %#v", cfg.TargetContainers)
	}
}
