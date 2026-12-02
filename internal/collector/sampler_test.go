package collector

import (
	"context"
	"runtime"
	"testing"
	"time"

	"kapex_health_monitor/internal/config"
)

func TestSamplerPublishesErrorsAndSupportsConcurrentSnapshots(t *testing.T) {
	cfg := config.Config{
		ProjectID: "test", SampleInterval: time.Second,
		DockerSocket: t.TempDir() + "/missing-docker.sock",
	}
	sampler := NewSampler(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 2200*time.Millisecond)
	defer cancel()
	go sampler.Run(ctx)

	readersDone := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			for {
				select {
				case <-readersDone:
					return
				case <-ctx.Done():
					return
				default:
					_ = sampler.Snapshot()
				}
			}
		}()
	}
	<-ctx.Done()
	close(readersDone)

	snapshot := sampler.Snapshot()
	if !snapshot.Ready || snapshot.Timestamp.IsZero() {
		t.Fatal("sampling should publish a timestamped snapshot")
	}
	expected := "error"
	if runtime.GOOS != "linux" {
		expected = "unsupported"
	}
	if snapshot.Collectors["containers"].Status != expected {
		t.Fatalf("Docker failure should be surfaced, got %+v", snapshot.Collectors["containers"])
	}
}
