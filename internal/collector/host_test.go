package collector

import "testing"

func TestDiskFiltersExcludePseudoFilesystemsWithoutWhitelistingRealOnes(t *testing.T) {
	if !pseudoFilesystems["tmpfs"] || !skipMount("/proc") || !skipMount("/sys/kernel") {
		t.Fatal("temporary and virtual system mounts must be filtered")
	}
	if pseudoFilesystems["bcachefs"] || pseudoFilesystems["xfs"] || skipMount("/data") {
		t.Fatal("unknown and real filesystem mounts must not be hidden by a whitelist")
	}
}
