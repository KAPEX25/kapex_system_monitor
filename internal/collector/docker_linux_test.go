//go:build linux

package collector

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"kapex_health_monitor/internal/config"
)

func TestCollectContainersFiltersTargetsAndDecodesMetrics(t *testing.T) {
	socket := startMockDocker(t)
	cfg := config.Config{
		DockerSocket: socket, TargetProject: "shop", TargetServices: []string{"web"},
	}
	containers, status := collectContainers(context.Background(), cfg)
	if status.Status != "ok" || len(containers) != 1 {
		t.Fatalf("unexpected target result: status=%+v containers=%+v", status, containers)
	}
	web := containers[0]
	if web.Name != "web" || web.Status != "running" || web.RestartCount == nil || *web.RestartCount != 2 {
		t.Fatalf("incorrect container identity/status: %+v", web)
	}
	if web.CPUUsagePercent == nil || *web.CPUUsagePercent != 200 {
		t.Fatalf("CPU percentage = %v, want 200", web.CPUUsagePercent)
	}
	if web.MemoryUsedBytes == nil || *web.MemoryUsedBytes != 600 || web.MemoryLimitBytes == nil || *web.MemoryLimitBytes != 1200 ||
		web.MemoryUsagePercent == nil || *web.MemoryUsagePercent != 50 {
		t.Fatalf("incorrect memory metrics: %+v", web)
	}
	if web.PIDs == nil || *web.PIDs != 3 || web.NetworkRXBytes == nil || *web.NetworkRXBytes != 17 ||
		web.NetworkTXBytes == nil || *web.NetworkTXBytes != 27 || web.BlockReadBytes == nil || *web.BlockReadBytes != 31 ||
		web.BlockWriteBytes == nil || *web.BlockWriteBytes != 47 {
		t.Fatalf("incorrect process/network/block metrics: %+v", web)
	}
	encoded, err := json.Marshal(web)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["memory_used_bytes"] != float64(600) {
		t.Fatalf("byte units missing in JSON: %s", encoded)
	}
}

func TestCollectContainersReturnsMultipleTargetsAndNullUnlimitedLimit(t *testing.T) {
	socket := startMockDocker(t)
	containers, status := collectContainers(context.Background(), config.Config{
		DockerSocket: socket, TargetProject: "shop",
	})
	if status.Status != "ok" || len(containers) != 2 {
		t.Fatalf("expected two project containers, got %+v %+v", status, containers)
	}
	var databaseFound bool
	for _, item := range containers {
		if item.Name == "database" {
			databaseFound = true
			if item.Status != "exited" || item.RestartCount == nil || *item.RestartCount != 4 {
				t.Fatalf("stopped container status/restarts missing: %+v", item)
			}
			if item.MemoryLimitBytes != nil || item.CPUUsagePercent != nil || item.MemoryUsedBytes != nil ||
				item.NetworkRXBytes != nil || item.BlockReadBytes != nil {
				t.Fatalf("unlimited/stopped metrics should be null: %+v", item)
			}
		}
	}
	if !databaseFound {
		t.Fatalf("database target missing from %+v", containers)
	}
}

func TestCollectContainersReportsMissingTargets(t *testing.T) {
	socket := startMockDocker(t)
	containers, status := collectContainers(context.Background(), config.Config{
		DockerSocket: socket, TargetProject: "missing",
	})
	if len(containers) != 0 || status.Status != "error" || status.Error == "" {
		t.Fatalf("missing targets must be explicit, got %+v %+v", containers, status)
	}
}

func startMockDocker(t *testing.T) string {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "docker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1.41/containers/json":
			_, _ = w.Write([]byte(`[
				{"Id":"web-id","Names":["/web"],"State":"running","Labels":{"com.docker.compose.project":"shop","com.docker.compose.service":"web"}},
				{"Id":"db-id","Names":["/database"],"State":"exited","Labels":{"com.docker.compose.project":"shop","com.docker.compose.service":"db"}}
			]`))
		case "/v1.41/containers/web-id/json":
			_, _ = w.Write([]byte(`{"RestartCount":2,"HostConfig":{"Memory":1200},"State":{"Status":"running"}}`))
		case "/v1.41/containers/db-id/json":
			_, _ = w.Write([]byte(`{"RestartCount":4,"HostConfig":{"Memory":0},"State":{"Status":"exited"}}`))
		case "/v1.41/containers/web-id/stats":
			_, _ = w.Write([]byte(`{
				"cpu_stats":{"cpu_usage":{"total_usage":3000,"percpu_usage":[1,2]},"system_cpu_usage":4000,"online_cpus":2},
				"precpu_stats":{"cpu_usage":{"total_usage":1000},"system_cpu_usage":2000},
				"memory_stats":{"usage":700,"limit":999999,"stats":{"total_inactive_file":100}},
				"pids_stats":{"current":3},
				"networks":{"eth0":{"rx_bytes":10,"tx_bytes":20},"eth1":{"rx_bytes":7,"tx_bytes":7}},
				"blkio_stats":{"io_service_bytes_recursive":[{"op":"read","value":11},{"op":"Read","value":20},{"op":"write","value":47}]}
			}`))
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() {
		_ = server.Close()
		_ = os.Remove(socket)
	})
	return socket
}
