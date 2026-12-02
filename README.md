# Kapex Health Monitor

Kapex Health Monitor is a per-Compose-project sidecar. Each instance samples
its selected Compose containers and the Linux environment it can actually
read, then serves cached measurements over an authenticated REST API. It does
not store history or provide a dashboard. The application must not depend on
the monitor to remain available.

## Compose deployment (Linux)

The included `docker-compose.yml` is a Linux example with an `app` service and
the monitor on a Compose-scoped Docker network. It publishes no host port
and does not make the application depend on the monitor. From this directory:

```sh
export API_TOKEN="$(openssl rand -hex 32)"
export DOCKER_GID="$(stat -c '%g' /var/run/docker.sock)"
docker compose up -d
```

Services on the same Compose network can reach `http://kapex_health_monitor:8099`.
Keep the token outside source control. For another project, copy the monitor
service and network configuration into that project's Compose file, set a
unique `PROJECT_ID` and token, and select only the desired service labels or
container names. The image is published as both
`ghcr.io/kapex25/kapex_health_monitor` and the repository-compatible
`ghcr.io/kapex25/kapex_system_monitor`; for a fork, use its owner namespace.

The compose example also mounts the host root read-only to discover host
partitions and host `/proc`/`/sys`. That is broad host filesystem visibility,
not a harmless or minimal mount. Remove `HOST_ROOT` and the `/host` mount if
container/VM metrics are sufficient. Docker socket access is required for
container discovery and statistics. A read-only bind mount of the socket does
**not** prevent Docker API mutations: possession of the socket effectively
grants host-root-equivalent control of the Docker daemon. Only deploy this
sidecar where that trust is acceptable. `DOCKER_GID` must match the socket's
group so the non-root process can access it; socket permission failures are
reported as a degraded container collector, not silently treated as empty
metrics.

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8099` | HTTP listen port inside the container (1-65535). |
| `PROJECT_ID` | `default` | Identifier returned for this monitor instance. |
| `API_TOKEN` | required | Bearer token or `X-API-Token` value. Never log or commit it. |
| `ALLOW_INSECURE` | `false` | Must explicitly be `true` to run without a token; development only. |
| `SAMPLE_INTERVAL` | `2s` | Background sampling interval from `1s` to `1m`. |
| `TARGET_CONTAINERS` | none | Comma-separated exact container names or IDs/prefixes. |
| `TARGET_PROJECT` | none | Exact `com.docker.compose.project` label to select. |
| `TARGET_SERVICES` | none | Optional comma-separated service labels; requires `TARGET_PROJECT`. |
| `DOCKER_SOCKET` | `/var/run/docker.sock` | Docker Engine Unix socket path (Linux). |
| `HOST_ROOT` | none | Read-only host root mounted inside the monitor, e.g. `/host`. |
| `DOCKER_GID` | required by Compose example | Supplementary group matching the Docker socket's group. |

At least one explicit container selector (`TARGET_CONTAINERS` or
`TARGET_PROJECT`) is required. Supplying both selects the union of those
targets. `WATCH_PIDS` is not used for container discovery.

## API

All endpoints except `/ping` require `Authorization: Bearer <API_TOKEN>` or
`X-API-Token: <API_TOKEN>`. CORS is disabled. Errors use
`{"error":{"code":"...","message":"..."}}`. Each sample has a UTC timestamp;
unavailable percentages and limits are `null`, while byte counters are bytes.
An initial response reports `ready: false`; collector failures appear with
`status: "error"` or `"degraded"` and a reason.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/ping` | Unauthenticated liveness check. |
| GET | `/health` | Readiness and collector status. |
| GET | `/api/v1/host` | Host metadata and all host metrics. |
| GET | `/api/v1/host/cpu` | Host CPU usage and logical cores. |
| GET | `/api/v1/host/memory` | Host memory in bytes and usage percentage. |
| GET | `/api/v1/host/disks` | Discovered real filesystems and byte totals. |
| GET | `/api/v1/host/network` | Interface RX/TX byte counters. |
| GET | `/api/v1/projects` | Container targets selected for this instance. |
| GET | `/api/v1/projects/{id}` | A target by container name or full ID. |
| GET | `/api/v1/projects/{id}/metrics` | Metrics for a target. |
| GET | `/api/v1/metrics` | Combined host and container snapshot. |

Example:

```sh
curl -H "Authorization: Bearer $API_TOKEN" \
  http://kapex_health_monitor:8099/api/v1/metrics
```

```json
{
  "timestamp": "2026-12-02T18:00:00Z",
  "age_seconds": 0.4,
  "ready": true,
  "project_id": "kapex-demo",
  "host": {
    "source": "linux-host-mounted",
    "virtualized": null,
    "hostname": "linux-host",
    "os": "ubuntu",
    "os_version": "24.04",
    "architecture": "amd64",
    "uptime_seconds": 12345,
    "cpu": {"usage_percent": 34.5, "logical_cores": 8},
    "memory": {
      "total_bytes": 17179869184,
      "used_bytes": 8589934592,
      "free_bytes": 8589934592,
      "usage_percent": 50
    },
    "disks": [],
    "network": [],
    "collectors": {"cpu": {"status": "ok"}}
  },
  "containers": [{
    "id": "container-id",
    "name": "app",
    "status": "running",
    "cpu_usage_percent": 12.4,
    "memory_used_bytes": 536870912,
    "memory_limit_bytes": 2147483648,
    "memory_usage_percent": 25,
    "pids": 12,
    "network_rx_bytes": 1024,
    "network_tx_bytes": 2048,
    "block_read_bytes": 0,
    "block_write_bytes": 0,
    "restart_count": 0
  }],
  "collectors": {
    "host": {"status": "ok"},
    "containers": {"status": "ok"}
  }
}
```

## Platform and security

Full container collection and host-mounted Linux metrics are implemented for
Linux Docker Engine. If `HOST_ROOT` is absent, host data is explicitly labeled
Linux containers are labeled `linux-container`; a native Linux process is
labeled `native-linux`. Neither label claims to be the physical host when the
process is inside a VM. With host mounts, the source is `linux-host-mounted`;
virtualization is reported as `true` or `null` when it cannot be identified (a
negative result is never guessed). Docker Desktop runs containers inside a
Linux VM, so a Linux sidecar cannot reliably report the physical
Windows/macOS host's CPU, memory, or disks. Its visible Linux VM is not
re-labeled as the physical host. Native Windows/macOS container-stat collection
is currently unsupported and reported as such.

Host root, `/proc`, and `/sys` access should be limited to a trusted deployment.
The host-root bind is read-only but exposes host files to the process. The
Docker socket is more sensitive still; never expose it to untrusted workloads.
The image runs as UID/GID `65532`; set `DOCKER_GID` to permit socket access.
Without that permission, host API/liveness remains available and collector
errors are surfaced.

## Development and release

Go 1.26 or newer is required. Dependencies are pinned in `go.mod`/`go.sum`.

```sh
go test ./...
go vet ./...
go run .
```

To run locally, set `API_TOKEN`, `TARGET_CONTAINERS` (or `TARGET_PROJECT`),
and `DOCKER_SOCKET`. Without a Docker socket, the service stays up and reports
the container collector as unavailable.

The multi-stage Dockerfile builds minimal `scratch` images for Linux AMD64 and
ARM64. GitHub Actions runs tests and vet before publishing version tags and
`latest` to GHCR. Compose host-root/socket mounts in the example are Linux
specific and should not be copied blindly to Docker Desktop.
