// kapex_health_monitor - CPU / RAM / disk durumunu JSON olarak sunan tek binary servis.
//
// Endpointler:
//
//	GET /health  -> tam rapor
//	GET /        -> aynısı
//	GET /ping    -> {"status":"ok"}
//
// Ortam değişkenleri (hepsi opsiyonel, varsayılanlar "tak çalıştır" içindir):
//
//	PORT        varsayılan 8099
//	HOST_ROOT   host kök dizininin container içindeki yolu; /host/proc varsa otomatik "/host"
//	DISK_PATHS  virgülle ayrılmış yollar; verilirse otomatik disk bulma yerine bunlar kullanılır
//	WATCH_PIDS  "proje" olarak izlenecek PID'ler (virgülle); boşsa servisin kendisi
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/common"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"
)

const sampleInterval = 2 * time.Second

var (
	ncpu       = runtime.NumCPU()
	hostRoot   = ""                   // "" ise host mount'u yok
	hostCtx    = context.Background() // CPU/RAM/disk okumaları için (host /proc'una yönlendirilebilir)
	dataSource = "native"             // host | container | native
)

type sample struct {
	mu         sync.RWMutex
	cpuSystem  float64
	cpuProject float64
	rssProject uint64
	procCount  int
	scope      string
}

var state sample

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// initHost: container'a host kökü bağlanmışsa (/:/host:ro,rslave) CPU/RAM/disk
// okumalarını host'un /proc, /sys, /etc dizinlerine yönlendirir.
func initHost() {
	root := os.Getenv("HOST_ROOT")
	if root == "" {
		if st, err := os.Stat("/host/proc/1"); err == nil && st.IsDir() {
			root = "/host"
		}
	}
	if root != "" {
		hostRoot = strings.TrimRight(root, "/")
		hostCtx = context.WithValue(context.Background(), common.EnvKey, common.EnvMap{
			common.HostProcEnvKey: hostRoot + "/proc",
			common.HostSysEnvKey:  hostRoot + "/sys",
			common.HostEtcEnvKey:  hostRoot + "/etc",
		})
		dataSource = "host"
		return
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		dataSource = "container"
	}
}

func human(n uint64) string {
	f := float64(n)
	for _, u := range []string{"B", "KB", "MB", "GB", "TB"} {
		if f < 1024 {
			if u == "B" {
				return fmt.Sprintf("%.0f B", f)
			}
			return fmt.Sprintf("%.2f %s", f, u)
		}
		f /= 1024
	}
	return fmt.Sprintf("%.2f PB", f)
}

func round(v float64, d int) float64 {
	p := 1.0
	for i := 0; i < d; i++ {
		p *= 10
	}
	return float64(int64(v*p+0.5)) / p
}

func watchedProcesses() ([]*process.Process, string) {
	raw := strings.TrimSpace(os.Getenv("WATCH_PIDS"))
	if raw == "" {
		p, err := process.NewProcess(int32(os.Getpid()))
		if err != nil {
			return nil, "process"
		}
		return []*process.Process{p}, "process"
	}
	var out []*process.Process
	for _, s := range strings.Split(raw, ",") {
		pid, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			continue
		}
		if p, err := process.NewProcess(int32(pid)); err == nil {
			out = append(out, p)
		}
	}
	return out, "pids"
}

func sampler() {
	// Not: süreç okumaları bilerek hostCtx KULLANMAZ; container'ın kendi PID alanını okur.
	procs, scope := watchedProcesses()
	_, _ = cpu.PercentWithContext(hostCtx, 0, false)
	for _, p := range procs {
		_, _ = p.CPUPercent()
	}
	for {
		time.Sleep(sampleInterval)

		var total float64
		var rss uint64
		alive := 0
		for _, p := range procs {
			c, err := p.CPUPercent()
			if err != nil {
				continue
			}
			alive++
			total += c
			if mi, err := p.MemoryInfo(); err == nil {
				rss += mi.RSS
			}
		}
		sys := 0.0
		if v, err := cpu.PercentWithContext(hostCtx, 0, false); err == nil && len(v) > 0 {
			sys = v[0]
		}

		state.mu.Lock()
		state.cpuSystem = round(sys, 1)
		state.cpuProject = round(total/float64(ncpu), 2)
		state.rssProject = rss
		state.procCount = alive
		state.scope = scope
		state.mu.Unlock()
	}
}

type diskInfo struct {
	Device      string  `json:"device"`
	Mount       string  `json:"mount"`
	Fstype      string  `json:"fstype"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	FreeBytes   uint64  `json:"free_bytes"`
	TotalHuman  string  `json:"total_human"`
	UsedHuman   string  `json:"used_human"`
	FreeHuman   string  `json:"free_human"`
	UsedPercent float64 `json:"used_percent"`
}

// Gerçek diskleri temsil eden dosya sistemleri (küçük harfle).
var realFS = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "zfs": true,
	"f2fs": true, "ntfs": true, "ntfs3": true, "fuseblk": true, "vfat": true, "fat32": true,
	"exfat": true, "refs": true, "apfs": true, "hfs": true, "ufs": true,
	"9p": true, "virtiofs": true, "drvfs": true,
}

var skipPrefixes = []string{
	"/proc", "/sys", "/dev", "/run", "/snap",
	"/var/lib/docker", "/var/lib/kubelet", "/var/lib/containers",
}

func skipMount(m string) bool {
	for _, p := range skipPrefixes {
		if m == p || strings.HasPrefix(m, p+"/") {
			return true
		}
	}
	if runtime.GOOS == "darwin" {
		// macOS: "/" mühürlü sistem birimi; gerçek doluluk Data biriminde.
		if m == "/" {
			return true
		}
		if strings.HasPrefix(m, "/System/Volumes/") && m != "/System/Volumes/Data" {
			return true
		}
	}
	return false
}

func disks() []diskInfo {
	type target struct{ device, mount, fstype string }
	var targets []target

	if raw := strings.TrimSpace(os.Getenv("DISK_PATHS")); raw != "" {
		for _, p := range strings.Split(raw, ",") {
			if p = strings.TrimSpace(p); p != "" {
				targets = append(targets, target{p, p, ""})
			}
		}
	} else if parts, err := disk.PartitionsWithContext(hostCtx, false); err == nil {
		best := map[string]target{} // aynı cihaz birden çok yere bağlıysa en kısa yolu al
		for _, p := range parts {
			if !realFS[strings.ToLower(p.Fstype)] || skipMount(p.Mountpoint) {
				continue
			}
			if c, ok := best[p.Device]; !ok || len(p.Mountpoint) < len(c.mount) {
				best[p.Device] = target{p.Device, p.Mountpoint, p.Fstype}
			}
		}
		for _, t := range best {
			targets = append(targets, t)
		}
		sort.Slice(targets, func(i, j int) bool { return targets[i].mount < targets[j].mount })
	}

	out := []diskInfo{}
	seen := map[string]bool{}
	for _, t := range targets {
		if seen[t.device] {
			continue
		}
		seen[t.device] = true

		path := t.mount
		if hostRoot != "" && os.Getenv("DISK_PATHS") == "" {
			path = hostRoot + t.mount // host diskleri /host altından ölçülür
		}
		u, err := disk.Usage(path)
		if err != nil || u.Total == 0 {
			continue
		}
		out = append(out, diskInfo{
			Device: t.device, Mount: t.mount, Fstype: t.fstype,
			TotalBytes: u.Total, UsedBytes: u.Used, FreeBytes: u.Free,
			TotalHuman: human(u.Total), UsedHuman: human(u.Used), FreeHuman: human(u.Free),
			UsedPercent: round(u.UsedPercent, 1),
		})
	}
	return out
}

func report() map[string]any {
	vm, _ := mem.VirtualMemoryWithContext(hostCtx)
	hi, _ := host.InfoWithContext(hostCtx)

	state.mu.RLock()
	cpuSys, cpuProj, rss, cnt, scope := state.cpuSystem, state.cpuProject, state.rssProject, state.procCount, state.scope
	state.mu.RUnlock()

	var memTotal, memUsed uint64
	var memPct, projPct float64
	if vm != nil && vm.Total > 0 {
		memTotal = vm.Total
		memUsed = vm.Total - vm.Available
		memPct = round(float64(memUsed)/float64(vm.Total)*100, 1)
		projPct = round(float64(rss)/float64(vm.Total)*100, 2)
	}

	hostname, osName, osRelease := "", runtime.GOOS, ""
	var uptime uint64
	if hi != nil {
		hostname, osName, osRelease, uptime = hi.Hostname, hi.OS, hi.PlatformVersion, hi.Uptime
	}

	return map[string]any{
		"service":   "kapex_health_monitor",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"host": map[string]any{
			"os": osName, "os_release": osRelease, "arch": runtime.GOARCH,
			"hostname": hostname, "uptime_seconds": uptime,
			// host: gerçek makine | container: container/VM görünümü | native: doğrudan çalışıyor
			"data_source": dataSource,
		},
		"cpu": map[string]any{
			"cores":                 ncpu,
			"system_percent":        cpuSys,
			"project_percent":       cpuProj,
			"project_scope":         scope,
			"project_process_count": cnt,
		},
		"memory": map[string]any{
			"total_bytes":     memTotal,
			"used_bytes":      memUsed,
			"total_human":     human(memTotal),
			"used_human":      human(memUsed),
			"used_percent":    memPct,
			"project_bytes":   rss,
			"project_human":   human(rss),
			"project_percent": projPct,
		},
		"disks": disks(),
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	port := envOr("PORT", "8099")

	// scratch imajında curl yok; Docker HEALTHCHECK bu bayrağı kullanır.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		c := http.Client{Timeout: 3 * time.Second}
		resp, err := c.Get("http://127.0.0.1:" + port + "/ping")
		if err != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		os.Exit(0)
	}

	initHost()
	go sampler()

	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, report())
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			writeJSON(w, 404, map[string]string{"error": "not_found"})
			return
		}
		writeJSON(w, 200, report())
	})

	log.Printf("kapex_health_monitor :%s üzerinde çalışıyor (veri kaynağı: %s)", port, dataSource)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
