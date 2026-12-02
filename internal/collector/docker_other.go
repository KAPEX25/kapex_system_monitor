//go:build !linux

package collector

import (
	"context"

	"kapex_health_monitor/internal/config"
	"kapex_health_monitor/internal/model"
)

func collectContainers(context.Context, config.Config) ([]model.Container, model.CollectorStatus) {
	return []model.Container{}, model.CollectorStatus{
		Status: "unsupported",
		Error:  "Docker Engine socket collection is supported only on Linux",
	}
}
