//go:build linux

package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"kapex_health_monitor/internal/config"
	"kapex_health_monitor/internal/model"
)

type dockerContainer struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	State  string            `json:"State"`
	Status string            `json:"Status"`
	Labels map[string]string `json:"Labels"`
}

type dockerInspect struct {
	RestartCount uint64 `json:"RestartCount"`
	HostConfig   struct {
		Memory int64 `json:"Memory"`
	} `json:"HostConfig"`
	State struct {
		Status string `json:"Status"`
	} `json:"State"`
}

type dockerStats struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage  uint64   `json:"total_usage"`
			PercpuUsage []uint64 `json:"percpu_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs     uint32 `json:"online_cpus"`
	} `json:"cpu_stats"`
	PreCPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`
	MemoryStats struct {
		Usage *uint64           `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
	PIDsStats struct {
		Current *uint64 `json:"current"`
	} `json:"pids_stats"`
	Networks map[string]struct {
		RxBytes uint64 `json:"rx_bytes"`
		TxBytes uint64 `json:"tx_bytes"`
	} `json:"networks"`
	BlkioStats struct {
		IOServiceBytes []struct {
			Op    string `json:"op"`
			Value uint64 `json:"value"`
		} `json:"io_service_bytes_recursive"`
		IOServiceBytesAlt []struct {
			Op    string `json:"op"`
			Value uint64 `json:"value"`
		} `json:"io_service_bytes"`
	} `json:"blkio_stats"`
}

func collectContainers(ctx context.Context, cfg config.Config) ([]model.Container, model.CollectorStatus) {
	client := newDockerClient(cfg.DockerSocket)
	var containers []dockerContainer
	if err := client.get(ctx, "/containers/json?all=1", &containers); err != nil {
		return []model.Container{}, model.CollectorStatus{Status: "error", Error: err.Error()}
	}

	targets := make([]dockerContainer, 0)
	for _, item := range containers {
		if matchesTarget(item, cfg) {
			targets = append(targets, item)
		}
	}
	if len(targets) == 0 {
		return []model.Container{}, model.CollectorStatus{Status: "error", Error: "no configured target containers found"}
	}

	out := make([]model.Container, 0, len(targets))
	var partialError bool
	for _, target := range targets {
		container, err := client.sample(ctx, target)
		if err != nil {
			partialError = true
			container = model.Container{ID: target.ID, Name: primaryName(target.Names), Status: target.State, Error: err.Error()}
		}
		out = append(out, container)
	}
	status := model.CollectorStatus{Status: "ok"}
	if partialError {
		status = model.CollectorStatus{Status: "degraded", Error: "one or more target containers could not be fully sampled"}
	}
	return out, status
}

func matchesTarget(item dockerContainer, cfg config.Config) bool {
	for _, target := range cfg.TargetContainers {
		if target == item.ID || (len(target) >= 4 && strings.HasPrefix(item.ID, target)) {
			return true
		}
		for _, name := range item.Names {
			if strings.TrimPrefix(name, "/") == strings.TrimPrefix(target, "/") {
				return true
			}
		}
	}
	if cfg.TargetProject != "" && item.Labels["com.docker.compose.project"] == cfg.TargetProject {
		if len(cfg.TargetServices) == 0 {
			return true
		}
		for _, service := range cfg.TargetServices {
			if item.Labels["com.docker.compose.service"] == service {
				return true
			}
		}
	}
	return false
}

func primaryName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.TrimPrefix(names[0], "/")
}

type dockerClient struct {
	http *http.Client
}

func newDockerClient(socket string) dockerClient {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", socket)
		},
	}
	return dockerClient{
		http: &http.Client{Transport: transport, Timeout: 10 * time.Second},
	}
}

func (c dockerClient) get(ctx context.Context, path string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/v1.41"+path, nil)
	if err != nil {
		return fmt.Errorf("create Docker API request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if errorsIsPermission(err) {
			return fmt.Errorf("cannot access Docker socket; verify its path and permissions")
		}
		return fmt.Errorf("Docker API unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Docker API returned HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(target); err != nil {
		return fmt.Errorf("decode Docker API response: %w", err)
	}
	return nil
}

func (c dockerClient) sample(ctx context.Context, item dockerContainer) (model.Container, error) {
	result := model.Container{
		ID: item.ID, Name: primaryName(item.Names), Status: item.State,
		CPUUsagePercent: nil, MemoryUsagePercent: nil,
	}
	var inspect dockerInspect
	if err := c.get(ctx, "/containers/"+url.PathEscape(item.ID)+"/json", &inspect); err != nil {
		return result, err
	}
	restarts := inspect.RestartCount
	result.RestartCount = &restarts
	if inspect.State.Status != "" {
		result.Status = inspect.State.Status
	}
	if result.Status != "running" {
		return result, nil
	}

	var stats dockerStats
	if err := c.get(ctx, "/containers/"+url.PathEscape(item.ID)+"/stats?stream=false", &stats); err != nil {
		return result, err
	}
	cpuCurrent := stats.CPUStats.CPUUsage.TotalUsage
	cpuPrevious := stats.PreCPUStats.CPUUsage.TotalUsage
	systemCurrent := stats.CPUStats.SystemCPUUsage
	systemPrevious := stats.PreCPUStats.SystemCPUUsage
	cpus := stats.CPUStats.OnlineCPUs
	if cpus == 0 {
		cpus = uint32(len(stats.CPUStats.CPUUsage.PercpuUsage))
	}
	if cpuCurrent > cpuPrevious && systemCurrent > systemPrevious && cpus > 0 {
		result.CPUUsagePercent = floatPtr(round(float64(cpuCurrent-cpuPrevious)/float64(systemCurrent-systemPrevious)*float64(cpus)*100, 2))
	}

	cache := stats.MemoryStats.Stats["total_inactive_file"]
	if cache == 0 {
		cache = stats.MemoryStats.Stats["cache"]
	}
	var memoryUsed *uint64
	if stats.MemoryStats.Usage != nil {
		used := *stats.MemoryStats.Usage
		if cache < used {
			used -= cache
		}
		memoryUsed = uint64Ptr(used)
	}
	result.MemoryUsedBytes = memoryUsed
	if inspect.HostConfig.Memory > 0 && memoryUsed != nil {
		limit := uint64(inspect.HostConfig.Memory)
		result.MemoryLimitBytes = &limit
		result.MemoryUsagePercent = floatPtr(round(float64(*memoryUsed)/float64(limit)*100, 2))
	}
	result.PIDs = stats.PIDsStats.Current
	if stats.Networks != nil {
		rx, tx := uint64(0), uint64(0)
		for _, counter := range stats.Networks {
			rx += counter.RxBytes
			tx += counter.TxBytes
		}
		result.NetworkRXBytes = &rx
		result.NetworkTXBytes = &tx
	}
	ioCounters := stats.BlkioStats.IOServiceBytes
	if len(ioCounters) == 0 {
		ioCounters = stats.BlkioStats.IOServiceBytesAlt
	}
	if ioCounters != nil {
		read, written := uint64(0), uint64(0)
		for _, counter := range ioCounters {
			switch strings.ToLower(counter.Op) {
			case "read":
				read += counter.Value
			case "write":
				written += counter.Value
			}
		}
		result.BlockReadBytes = &read
		result.BlockWriteBytes = &written
	}
	return result, nil
}

func errorsIsPermission(err error) bool {
	return os.IsPermission(err)
}
