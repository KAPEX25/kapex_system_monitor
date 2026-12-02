//go:build !linux

package collector

import (
	"context"
	"runtime"
	"strings"
)

func withHostPaths(ctx context.Context, _ string) context.Context { return ctx }

func defaultHostSource() string { return "native-" + runtime.GOOS }

func detectVirtualization(_ string) *bool { return nil }

var pseudoFilesystems = map[string]bool{
	"tmpfs": true, "devtmpfs": true, "squashfs": true, "overlay": true,
}

func skipMount(mount string) bool {
	return strings.HasPrefix(mount, "/proc") || strings.HasPrefix(mount, "/sys")
}
