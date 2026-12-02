package model

import "time"

type CollectorStatus struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type CPU struct {
	UsagePercent *float64 `json:"usage_percent"`
	LogicalCores *int     `json:"logical_cores"`
}

type Memory struct {
	TotalBytes   *uint64  `json:"total_bytes"`
	UsedBytes    *uint64  `json:"used_bytes"`
	FreeBytes    *uint64  `json:"free_bytes"`
	UsagePercent *float64 `json:"usage_percent"`
}

type Disk struct {
	Device       string   `json:"device"`
	MountPoint   string   `json:"mount_point"`
	Filesystem   string   `json:"filesystem"`
	TotalBytes   uint64   `json:"total_bytes"`
	UsedBytes    uint64   `json:"used_bytes"`
	FreeBytes    uint64   `json:"free_bytes"`
	UsagePercent *float64 `json:"usage_percent"`
}

type Network struct {
	Interface string `json:"interface"`
	RXBytes   uint64 `json:"rx_bytes"`
	TXBytes   uint64 `json:"tx_bytes"`
}

type Host struct {
	Source        string                     `json:"source"`
	Virtualized   *bool                      `json:"virtualized"`
	Hostname      string                     `json:"hostname"`
	OS            string                     `json:"os"`
	OSVersion     string                     `json:"os_version"`
	Architecture  string                     `json:"architecture"`
	UptimeSeconds uint64                     `json:"uptime_seconds"`
	CPU           CPU                        `json:"cpu"`
	Memory        Memory                     `json:"memory"`
	Disks         []Disk                     `json:"disks"`
	Network       []Network                  `json:"network"`
	Collectors    map[string]CollectorStatus `json:"collectors"`
}

type Container struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Status             string   `json:"status"`
	CPUUsagePercent    *float64 `json:"cpu_usage_percent"`
	MemoryUsedBytes    *uint64  `json:"memory_used_bytes"`
	MemoryLimitBytes   *uint64  `json:"memory_limit_bytes"`
	MemoryUsagePercent *float64 `json:"memory_usage_percent"`
	PIDs               *uint64  `json:"pids"`
	NetworkRXBytes     *uint64  `json:"network_rx_bytes"`
	NetworkTXBytes     *uint64  `json:"network_tx_bytes"`
	BlockReadBytes     *uint64  `json:"block_read_bytes"`
	BlockWriteBytes    *uint64  `json:"block_write_bytes"`
	RestartCount       *uint64  `json:"restart_count"`
	Error              string   `json:"error,omitempty"`
}

type Snapshot struct {
	Timestamp  time.Time                  `json:"timestamp"`
	AgeSeconds float64                    `json:"age_seconds"`
	Ready      bool                       `json:"ready"`
	ProjectID  string                     `json:"project_id"`
	Host       Host                       `json:"host"`
	Containers []Container                `json:"containers"`
	Collectors map[string]CollectorStatus `json:"collectors"`
}

type Health struct {
	Status     string                     `json:"status"`
	Ready      bool                       `json:"ready"`
	ProjectID  string                     `json:"project_id"`
	Timestamp  time.Time                  `json:"timestamp,omitempty"`
	Collectors map[string]CollectorStatus `json:"collectors"`
}

type ErrorResponse struct {
	Error APIError `json:"error"`
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
