package api

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"

	"kapex_health_monitor/internal/config"
	"kapex_health_monitor/internal/model"
)

type snapshotter interface {
	Snapshot() model.Snapshot
}

func NewHandler(cfg config.Config, snapshots snapshotter) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("GET /health", protect(cfg, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		snapshot := snapshots.Snapshot()
		status := "ok"
		code := http.StatusOK
		if !snapshot.Ready {
			status, code = "starting", http.StatusServiceUnavailable
		} else if hasCollectorError(snapshot.Collectors) {
			status = "degraded"
		}
		writeJSON(w, code, model.Health{
			Status: status, Ready: snapshot.Ready, ProjectID: cfg.ProjectID,
			Timestamp: snapshot.Timestamp, Collectors: snapshot.Collectors,
		})
	})))
	mux.Handle("GET /api/v1/host", protect(cfg, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		snapshot := snapshots.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{"timestamp": snapshot.Timestamp, "host": snapshot.Host, "collectors": snapshot.Host.Collectors})
	})))
	mux.Handle("GET /api/v1/host/cpu", protect(cfg, hostField(snapshots, "cpu")))
	mux.Handle("GET /api/v1/host/memory", protect(cfg, hostField(snapshots, "memory")))
	mux.Handle("GET /api/v1/host/disks", protect(cfg, hostField(snapshots, "disks")))
	mux.Handle("GET /api/v1/host/network", protect(cfg, hostField(snapshots, "network")))
	mux.Handle("GET /api/v1/projects", protect(cfg, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		snapshot := snapshots.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{
			"project_id": cfg.ProjectID, "timestamp": snapshot.Timestamp,
			"containers": snapshot.Containers, "collector": snapshot.Collectors["containers"],
		})
	})))
	mux.Handle("GET /api/v1/projects/{id}", protect(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		snapshot := snapshots.Snapshot()
		container, ok := findContainer(snapshot.Containers, r.PathValue("id"))
		if !ok {
			writeError(w, http.StatusNotFound, "target_not_found", "configured target container was not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"timestamp": snapshot.Timestamp, "container": container})
	})))
	mux.Handle("GET /api/v1/projects/{id}/metrics", protect(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		snapshot := snapshots.Snapshot()
		container, ok := findContainer(snapshot.Containers, r.PathValue("id"))
		if !ok {
			writeError(w, http.StatusNotFound, "target_not_found", "configured target container was not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"timestamp": snapshot.Timestamp, "container": container})
	})))
	mux.Handle("GET /api/v1/metrics", protect(cfg, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		snapshot := snapshots.Snapshot()
		writeJSON(w, http.StatusOK, snapshot)
	})))
	mux.Handle("GET /", protect(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		writeJSON(w, http.StatusOK, snapshots.Snapshot())
	})))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
	})
	return mux
}

func hostField(snapshots snapshotter, field string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		snapshot := snapshots.Snapshot()
		var value any
		switch field {
		case "cpu":
			value = snapshot.Host.CPU
		case "memory":
			value = snapshot.Host.Memory
		case "disks":
			value = snapshot.Host.Disks
		case "network":
			value = snapshot.Host.Network
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"timestamp": snapshot.Timestamp, "source": snapshot.Host.Source,
			"data": value, "collector": snapshot.Host.Collectors[field],
		})
	}
}

func protect(cfg config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg.AllowInsecure && cfg.APIToken == "" {
			next.ServeHTTP(w, r)
			return
		}
		token := strings.TrimSpace(r.Header.Get("X-API-Token"))
		if token == "" {
			auth := r.Header.Get("Authorization")
			if strings.HasPrefix(auth, "Bearer ") {
				token = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			}
		}
		if len(token) != len(cfg.APIToken) || subtle.ConstantTimeCompare([]byte(token), []byte(cfg.APIToken)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "valid API token required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func findContainer(containers []model.Container, id string) (model.Container, bool) {
	for _, container := range containers {
		if container.ID == id || container.Name == id {
			return container, true
		}
	}
	return model.Container{}, false
}

func hasCollectorError(collectors map[string]model.CollectorStatus) bool {
	for _, collector := range collectors {
		if collector.Status == "error" || collector.Status == "degraded" || collector.Status == "unsupported" {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, code int, key, message string) {
	writeJSON(w, code, model.ErrorResponse{Error: model.APIError{Code: key, Message: message}})
}
