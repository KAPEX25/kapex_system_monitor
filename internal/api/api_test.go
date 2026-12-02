package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kapex_health_monitor/internal/config"
	"kapex_health_monitor/internal/model"
)

type fixedSnapshot struct{ value model.Snapshot }

func (f fixedSnapshot) Snapshot() model.Snapshot { return f.value }

func TestAuthenticationAndPing(t *testing.T) {
	handler := NewHandler(config.Config{ProjectID: "test", APIToken: "correct-token"}, fixedSnapshot{})

	ping := httptest.NewRecorder()
	handler.ServeHTTP(ping, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if ping.Code != http.StatusOK {
		t.Fatalf("ping status = %d", ping.Code)
	}

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want 401", unauthorized.Code)
	}
	var body model.ErrorResponse
	if err := json.Unmarshal(unauthorized.Body.Bytes(), &body); err != nil || body.Error.Code != "unauthorized" {
		t.Fatalf("invalid error response: %s (%v)", unauthorized.Body.String(), err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil)
	request.Header.Set("Authorization", "Bearer correct-token")
	authorized := httptest.NewRecorder()
	handler.ServeHTTP(authorized, request)
	if authorized.Code != http.StatusOK {
		t.Fatalf("authorized status = %d", authorized.Code)
	}
}

func TestRoutesReturnSnapshotAndNotFound(t *testing.T) {
	stamp := time.Now().UTC()
	snapshot := model.Snapshot{
		Ready: true, Timestamp: stamp, ProjectID: "shop",
		Host:       model.Host{Source: "linux-host-mounted"},
		Containers: []model.Container{{ID: "container-1", Name: "web", Status: "running"}},
		Collectors: map[string]model.CollectorStatus{"containers": {Status: "ok"}},
	}
	handler := NewHandler(config.Config{ProjectID: "shop", APIToken: "token"}, fixedSnapshot{snapshot})

	for _, path := range []string{"/health", "/api/v1/host", "/api/v1/host/cpu", "/api/v1/host/memory",
		"/api/v1/host/disks", "/api/v1/host/network", "/api/v1/projects", "/api/v1/projects/web",
		"/api/v1/projects/container-1/metrics", "/api/v1/metrics"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("X-API-Token", "token")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Errorf("%s status = %d, body=%s", path, response.Code, response.Body.String())
		}
		var body any
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Errorf("%s returned invalid JSON: %v", path, err)
		}
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/missing", nil)
	request.Header.Set("X-API-Token", "token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("missing target status = %d, want 404", response.Code)
	}
}

func TestHealthReportsCollectorFailureWithoutTakingServiceDown(t *testing.T) {
	handler := NewHandler(config.Config{ProjectID: "shop", APIToken: "token"}, fixedSnapshot{model.Snapshot{
		Ready: true,
		Collectors: map[string]model.CollectorStatus{
			"host":       {Status: "error", Error: "host metrics unavailable"},
			"containers": {Status: "unsupported"},
		},
	}})
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	request.Header.Set("X-API-Token", "token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("health should stay available after collector failure: %d", response.Code)
	}
	var body model.Health
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "degraded" || !body.Ready {
		t.Fatalf("collector failures should be explicit: %+v", body)
	}
}

func TestHealthReportsInitialSamplingState(t *testing.T) {
	handler := NewHandler(config.Config{ProjectID: "shop", APIToken: "token"}, fixedSnapshot{})
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	request.Header.Set("X-API-Token", "token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("initial health status = %d, want 503", response.Code)
	}
}
