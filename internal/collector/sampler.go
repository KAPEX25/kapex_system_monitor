package collector

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"kapex_health_monitor/internal/config"
	"kapex_health_monitor/internal/model"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
)

type Sampler struct {
	cfg   config.Config
	mu    sync.RWMutex
	state model.Snapshot
}

func NewSampler(cfg config.Config) *Sampler {
	return &Sampler{cfg: cfg, state: model.Snapshot{
		ProjectID:  cfg.ProjectID,
		Containers: []model.Container{},
		Collectors: map[string]model.CollectorStatus{
			"host":       {Status: "pending"},
			"containers": {Status: "pending"},
		},
	}}
}

func (s *Sampler) Run(ctx context.Context) {
	s.collect(ctx)
	ticker := time.NewTicker(s.cfg.SampleInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.collect(ctx)
		}
	}
}

func (s *Sampler) Snapshot() model.Snapshot {
	s.mu.RLock()
	snapshot := cloneSnapshot(s.state)
	s.mu.RUnlock()
	if snapshot.Ready {
		snapshot.AgeSeconds = time.Since(snapshot.Timestamp).Seconds()
	}
	return snapshot
}

func (s *Sampler) collect(ctx context.Context) {
	hostInfo, hostStatus := collectHost(ctx, s.cfg.HostRoot)
	containers, containerStatus := collectContainers(ctx, s.cfg)
	snapshot := model.Snapshot{
		Timestamp:  time.Now().UTC(),
		Ready:      true,
		ProjectID:  s.cfg.ProjectID,
		Host:       hostInfo,
		Containers: containers,
		Collectors: map[string]model.CollectorStatus{
			"host":       hostStatus,
			"containers": containerStatus,
		},
	}
	s.mu.Lock()
	s.state = snapshot
	s.mu.Unlock()
}

func collectHost(ctx context.Context, root string) (model.Host, model.CollectorStatus) {
	hostCtx := ctx
	source := defaultHostSource()
	virtualized := (*bool)(nil)
	hostRootError := error(nil)
	if root != "" {
		root = strings.TrimRight(root, "/")
		if runtime.GOOS != "linux" {
			hostRootError = fmt.Errorf("HOST_ROOT mounts are supported only on Linux")
			root = ""
		} else if _, err := os.Stat(root + "/proc/1"); err != nil {
			hostRootError = err
			root = ""
		} else if _, err := os.Stat(root + "/sys"); err != nil {
			hostRootError = err
			root = ""
		} else {
			hostCtx = withHostPaths(ctx, root)
			source = "linux-host-mounted"
			virtualized = detectVirtualization(root + "/sys/class/dmi/id/sys_vendor")
		}
	}
	result := model.Host{
		Source:       source,
		Virtualized:  virtualized,
		OS:           runtime.GOOS,
		Architecture: runtime.GOARCH,
		Disks:        []model.Disk{},
		Network:      []model.Network{},
		Collectors:   make(map[string]model.CollectorStatus),
	}
	hostErr := false
	setStatus := func(key string, err error) {
		if err != nil {
			hostErr = true
			result.Collectors[key] = model.CollectorStatus{Status: "error", Error: err.Error()}
			return
		}
		result.Collectors[key] = model.CollectorStatus{Status: "ok"}
	}
	if hostRootError != nil {
		setStatus("source", hostRootError)
	}

	cores, coreErr := cpu.CountsWithContext(hostCtx, true)
	result.CPU.LogicalCores, coreErr = intPtrIfPositive(cores, coreErr)
	usage, err := cpu.PercentWithContext(hostCtx, 0, false)
	if err != nil || len(usage) == 0 {
		if err == nil {
			err = errNotReady
		}
		if coreErr != nil {
			err = coreErr
		}
		setStatus("cpu", err)
	} else {
		result.CPU.UsagePercent = floatPtr(round(usage[0], 2))
		setStatus("cpu", coreErr)
	}

	memory, err := mem.VirtualMemoryWithContext(hostCtx)
	if err != nil {
		setStatus("memory", err)
	} else if memory == nil || memory.Total == 0 {
		setStatus("memory", errNotReady)
	} else {
		result.Memory.TotalBytes = uint64Ptr(memory.Total)
		result.Memory.UsedBytes = uint64Ptr(memory.Used)
		result.Memory.FreeBytes = uint64Ptr(memory.Available)
		result.Memory.UsagePercent = floatPtr(round(memory.UsedPercent, 2))
		setStatus("memory", nil)
	}

	info, err := host.InfoWithContext(hostCtx)
	if err != nil {
		setStatus("system", err)
	} else {
		result.Hostname = info.Hostname
		result.OS = info.Platform
		result.OSVersion = info.PlatformVersion
		result.UptimeSeconds = info.Uptime
		setStatus("system", nil)
	}

	result.Disks, err = collectDisks(hostCtx, root)
	setStatus("disks", err)
	result.Network, err = collectNetwork(hostCtx)
	setStatus("network", err)

	status := model.CollectorStatus{Status: "ok"}
	if hostErr {
		status.Status = "degraded"
	}
	return result, status
}

func collectDisks(ctx context.Context, root string) ([]model.Disk, error) {
	partitions, err := disk.PartitionsWithContext(ctx, false)
	if err != nil {
		return []model.Disk{}, err
	}
	out := make([]model.Disk, 0, len(partitions))
	seen := map[string]bool{}
	usageErrors := 0
	for _, part := range partitions {
		if pseudoFilesystems[strings.ToLower(part.Fstype)] || strings.TrimSpace(part.Fstype) == "" ||
			skipMount(part.Mountpoint) || seen[part.Device] {
			continue
		}
		seen[part.Device] = true
		path := part.Mountpoint
		if root != "" {
			path = strings.TrimRight(root, "/") + "/" + strings.TrimLeft(part.Mountpoint, "/")
		}
		usage, usageErr := disk.UsageWithContext(ctx, path)
		if usageErr != nil {
			usageErrors++
			continue
		}
		out = append(out, model.Disk{
			Device: part.Device, MountPoint: part.Mountpoint, Filesystem: part.Fstype,
			TotalBytes: usage.Total, UsedBytes: usage.Used, FreeBytes: usage.Free,
			UsagePercent: floatPtr(round(usage.UsedPercent, 2)),
		})
	}
	if usageErrors > 0 {
		return out, fmt.Errorf("%d disk mount(s) could not be measured", usageErrors)
	}
	return out, nil
}

func collectNetwork(ctx context.Context) ([]model.Network, error) {
	counters, err := net.IOCountersWithContext(ctx, true)
	if err != nil {
		return []model.Network{}, err
	}
	out := make([]model.Network, 0, len(counters))
	for _, counter := range counters {
		out = append(out, model.Network{Interface: counter.Name, RXBytes: counter.BytesRecv, TXBytes: counter.BytesSent})
	}
	return out, nil
}

func cloneSnapshot(src model.Snapshot) model.Snapshot {
	dst := src
	dst.Containers = append([]model.Container(nil), src.Containers...)
	dst.Host.Disks = append([]model.Disk(nil), src.Host.Disks...)
	dst.Host.Network = append([]model.Network(nil), src.Host.Network...)
	dst.Host.Collectors = make(map[string]model.CollectorStatus, len(src.Host.Collectors))
	for k, v := range src.Host.Collectors {
		dst.Host.Collectors[k] = v
	}
	dst.Collectors = make(map[string]model.CollectorStatus, len(src.Collectors))
	for k, v := range src.Collectors {
		dst.Collectors[k] = v
	}
	return dst
}

func round(v float64, digits int) float64 {
	factor := 1.0
	for i := 0; i < digits; i++ {
		factor *= 10
	}
	return float64(int64(v*factor+0.5)) / factor
}

func floatPtr(v float64) *float64 { return &v }

func uint64Ptr(v uint64) *uint64 { return &v }

func intPtrIfPositive(v int, err error) (*int, error) {
	if err != nil {
		return nil, err
	}
	if v <= 0 {
		return nil, errNotReady
	}
	return &v, nil
}

var errNotReady = &notReadyError{}

type notReadyError struct{}

func (*notReadyError) Error() string { return "measurement is not available yet" }
