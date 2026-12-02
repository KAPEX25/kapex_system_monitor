//go:build linux

package collector

import (
	"context"
	"os"
	"strings"

	"github.com/shirou/gopsutil/v4/common"
)

func withHostPaths(ctx context.Context, root string) context.Context {
	return context.WithValue(ctx, common.EnvKey, common.EnvMap{
		common.HostProcEnvKey: root + "/proc",
		common.HostSysEnvKey:  root + "/sys",
		common.HostEtcEnvKey:  root + "/etc",
	})
}

func defaultHostSource() string {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return "linux-container"
	}
	if data, err := os.ReadFile("/proc/1/cgroup"); err == nil {
		text := strings.ToLower(string(data))
		for _, marker := range []string{"docker", "containerd", "kubepods", "podman", "lxc"} {
			if strings.Contains(text, marker) {
				return "linux-container"
			}
		}
	}
	return "native-linux"
}

func detectVirtualization(path string) *bool {
	vendor, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	product, _ := os.ReadFile(strings.TrimSuffix(path, "sys_vendor") + "product_name")
	signature := strings.ToLower(strings.TrimSpace(string(vendor)) + " " + strings.TrimSpace(string(product)))
	for _, marker := range []string{"docker", "virtualbox", "vmware", "qemu", "kvm", "xen", "hyper-v", "virtual machine"} {
		if strings.Contains(signature, marker) {
			virtualized := true
			return &virtualized
		}
	}
	return nil
}

var pseudoFilesystems = map[string]bool{
	"overlay": true, "tmpfs": true, "squashfs": true, "proc": true, "sysfs": true,
	"devtmpfs": true, "devpts": true, "cgroup": true, "cgroup2": true,
	"mqueue": true, "fusectl": true, "debugfs": true, "tracefs": true,
	"securityfs": true, "pstore": true, "bpf": true, "configfs": true,
	"ramfs": true, "autofs": true, "rpc_pipefs": true, "hugetlbfs": true,
	"nsfs": true, "binfmt_misc": true,
}

var skippedMountPrefixes = []string{
	"/proc", "/sys", "/dev", "/run", "/snap", "/var/lib/docker",
	"/var/lib/containerd", "/var/lib/kubelet", "/var/lib/containers",
}

func skipMount(mount string) bool {
	for _, prefix := range skippedMountPrefixes {
		if mount == prefix || strings.HasPrefix(mount, prefix+"/") {
			return true
		}
	}
	return false
}
