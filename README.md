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
Linux Docker Engine. Without `HOST_ROOT`, Linux container metrics are labeled
`linux-container`; a native Linux process is labeled `native-linux`. Neither
label claims to represent the physical host when the process is inside a VM.
With host mounts, the source is `linux-host-mounted`; virtualization is
reported as `true` or `null` when it cannot be identified (a negative result
is never guessed). Docker Desktop runs containers inside a Linux VM, so a Linux
sidecar cannot reliably report the physical Windows/macOS host's CPU, memory,
or disks. Its visible Linux VM is not re-labeled as the physical host. Native
Windows/macOS container-stat collection is currently unsupported and reported
as such.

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

## Türkçe

Kapex Health Monitor, her Docker Compose projesi için ayrı çalışan bir
**sidecar** servisidir. Yalnızca yapılandırılmış Compose container hedeflerini
ve erişebildiği Linux ortamının kaynaklarını arka planda ölçer; sonuçları
kimlik doğrulamalı REST API üzerinden sunar. Veritabanı, kalıcı ölçüm geçmişi
ve dashboard içermez. Ana uygulama bu servise bağımlı olmamalıdır.

### Linux'ta Compose ile çalıştırma

Bu depodaki `docker-compose.yml`, `app` servisiyle aynı Compose ağına bağlı bir
Health Monitor örneği içerir. Host portu yayınlamaz ve ana uygulamayı monitöre
bağımlı yapmaz:

```sh
export API_TOKEN="$(openssl rand -hex 32)"
export DOCKER_GID="$(stat -c '%g' /var/run/docker.sock)"
docker compose up -d
```

Var olan bir Compose projesine eklemek için aşağıdaki servisi aynı Compose
dosyasına koyun ve uygulama servislerinizi de `app-network` ağına bağlayın.
`TARGET_PROJECT`, Compose proje adı etiketiyle; `TARGET_SERVICES` ise izlenecek
servis adlarıyla eşleşmelidir:

```yaml
services:
  app:
    image: your-app:latest
    networks:
      - app-network

  kapex_health_monitor:
    image: ghcr.io/kapex25/kapex_health_monitor:latest
    restart: unless-stopped
    environment:
      PORT: "8099"
      PROJECT_ID: ${COMPOSE_PROJECT_NAME:-my-app}
      API_TOKEN: ${API_TOKEN:?Set API_TOKEN}
      SAMPLE_INTERVAL: ${SAMPLE_INTERVAL:-2s}
      TARGET_PROJECT: ${COMPOSE_PROJECT_NAME:?Set the Compose project name}
      TARGET_SERVICES: app,db
      HOST_ROOT: /host
    group_add:
      - ${DOCKER_GID:?Set DOCKER_GID}
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      # Optional, broad read-only host access for host metrics.
      - type: bind
        source: /
        target: /host
        read_only: true
        bind:
          propagation: rslave
    networks:
      - app-network

networks:
  app-network:
    driver: bridge
```

`TARGET_SERVICES` değerini kendi Compose servis adlarınızla değiştirin.
Host metriklerine ihtiyaç yoksa `HOST_ROOT` ortam değişkenini ve `/host`
mount'unu kaldırın. API'yi aynı ağa bağlı servislerden şöyle çağırabilirsiniz:

```sh
curl -H "Authorization: Bearer <API_TOKEN>" \
  http://kapex_health_monitor:8099/api/v1/metrics
```

Aynı Compose ağındaki servisler API'ye
`http://kapex_health_monitor:8099` adresinden erişebilir. Token'ı kaynak
kontrolüne eklemeyin. Başka bir projeye eklerken monitor servisini ve ağ
yapılandırmasını kopyalayın; her örnek için ayrı `PROJECT_ID` ve token
kullanın, yalnızca izlenecek servis etiketlerini veya container adlarını
seçin. İmaj hem `ghcr.io/kapex25/kapex_health_monitor` hem de depo adıyla
uyumlu `ghcr.io/kapex25/kapex_system_monitor` olarak yayımlanır. Fork
kullanıyorsanız kendi GitHub owner adınızı kullanın.

Örnek Compose yapılandırması host disklerini ve host `/proc`/`/sys` verilerini
okuyabilmek için host kök dizinini salt okunur bağlar. Bu, geniş kapsamlı bir
host dosya sistemi erişimidir; zararsız veya asgari bir mount değildir.
Container/VM ölçümleri yeterliyse `HOST_ROOT` ayarını ve `/host` mount'unu
kaldırın. Container keşfi ve metrikleri için Docker socket erişimi gerekir.
Socket'i salt okunur bind etmek Docker API mutasyonlarını engellemez; socket'e
erişim Docker daemon'ı üzerinden host-root seviyesinde yetki sağlayabilir.
Yalnızca bu güven sınırını kabul ettiğiniz ortamlarda çalıştırın.
`DOCKER_GID`, container'ın root olmayan kullanıcısının socket'e erişebilmesi
için socket'in grup ID'siyle eşleşmelidir. İzin hataları boş metrik gibi
gösterilmez; collector durumu hata olarak raporlanır.

### Yapılandırma değişkenleri

| Değişken | Varsayılan | Açıklama |
| --- | --- | --- |
| `PORT` | `8099` | Container içindeki HTTP portu; 1-65535 aralığında olmalı. |
| `PROJECT_ID` | `default` | Bu Health Monitor örneğinin kimliği. |
| `API_TOKEN` | zorunlu | `Bearer` veya `X-API-Token` ile gönderilen token. Loglamayın veya commit etmeyin. |
| `ALLOW_INSECURE` | `false` | Tokensız çalıştırmak için açıkça `true` yapılmalı; yalnızca geliştirme için. |
| `SAMPLE_INTERVAL` | `2s` | Arka plan ölçüm aralığı; `1s` ile `1m` arasında. |
| `TARGET_CONTAINERS` | yok | Virgülle ayrılmış container adı veya ID/prefix listesi. |
| `TARGET_PROJECT` | yok | `com.docker.compose.project` etiketiyle hedef Compose projesi. |
| `TARGET_SERVICES` | yok | İsteğe bağlı servis etiketleri; `TARGET_PROJECT` gerektirir. |
| `DOCKER_SOCKET` | `/var/run/docker.sock` | Linux Docker Engine Unix socket yolu. |
| `HOST_ROOT` | yok | Monitor içine bağlanan salt okunur host kökü; ör. `/host`. |
| `DOCKER_GID` | Compose örneğinde zorunlu | Docker socket'in grubuyla eşleşen ek grup ID'si. |

Container seçimi açıkça yapılandırılmalıdır: `TARGET_CONTAINERS` veya
`TARGET_PROJECT` değerlerinden en az biri zorunludur. İkisi de ayarlanırsa
hedeflerin birleşimi izlenir. `WATCH_PIDS`, container keşfi amacıyla
kullanılmaz.

### API

`/ping` dışındaki tüm endpoint'ler `Authorization: Bearer <API_TOKEN>` veya
`X-API-Token: <API_TOKEN>` ister. CORS varsayılan olarak kapalıdır. Hatalar
`{"error":{"code":"...","message":"..."}}` biçimindedir. Ölçümlerde UTC
zaman damgası bulunur; byte alanları byte cinsindendir. Kullanılamayan
yüzdeler ve limitler `null` olur. İlk örnekleme tamamlanmadıysa `ready: false`
döner; collector hataları durum ve açıklamayla belirtilir.

| Metot | Yol | Açıklama |
| --- | --- | --- |
| GET | `/ping` | Kimlik doğrulamasız canlılık kontrolü. |
| GET | `/health` | Hazırlık ve collector durumları. |
| GET | `/api/v1/host` | Host bilgileri ve tüm host metrikleri. |
| GET | `/api/v1/host/cpu` | CPU kullanımı ve mantıksal çekirdek sayısı. |
| GET | `/api/v1/host/memory` | Byte cinsinden host belleği ve kullanım yüzdesi. |
| GET | `/api/v1/host/disks` | Keşfedilen dosya sistemleri ve byte değerleri. |
| GET | `/api/v1/host/network` | Ağ arayüzlerinin RX/TX byte sayaçları. |
| GET | `/api/v1/projects` | Bu örnek için seçilmiş container hedefleri. |
| GET | `/api/v1/projects/{id}` | Adı veya tam ID'si ile container hedefi. |
| GET | `/api/v1/projects/{id}/metrics` | Seçilen container'ın metrikleri. |
| GET | `/api/v1/metrics` | Host ve container ölçümlerinin birleşik anlık görüntüsü. |

Birleşik yanıt örneği için yukarıdaki JSON örneğine bakın; alan adları ve
birimler dilden bağımsızdır.

### Platform ve güvenlik

Linux Docker Engine için container ölçümleri ve host mount'ları üzerinden
Linux host ölçümleri desteklenir. `HOST_ROOT` olmadan çalışan Linux container
kaynağı `linux-container` olarak belirtilir; native Linux süreci
`native-linux` olarak belirtilir. Bu kaynak adları, süreç sanal makinedeyse
verinin fiziksel host'a ait olduğunu iddia etmez. Host mount'ları kullanıldığında
kaynak `linux-host-mounted` olur; sanallaştırma saptanırsa `true`, emin
olunamazsa `null` raporlanır.

Docker Desktop container'ları Linux VM içinde çalıştırır. Bu nedenle Linux
sidecar, fiziksel Windows/macOS host'un CPU, bellek ve disklerini güvenilir
biçimde ölçemez; gördüğü Linux VM verisini fiziksel host diye etiketlemez.
Native Windows/macOS üzerinde Docker socket üzerinden container metrikleri
şu anda desteklenmez ve `unsupported` olarak raporlanır.

Host kök dizini, `/proc` ve `/sys` erişimini yalnızca güvenilir dağıtımlarda
kullanın. Salt okunur host-root mount'u bile host dosyalarını sürece görünür
kılar. Docker socket daha da hassastır; güvenilmeyen iş yüklerine açmayın.
İmaj `65532` UID/GID ile çalışır. Socket erişimi için `DOCKER_GID` değerini
ayarlayın; izin yoksa API ve canlılık kontrolü ayakta kalır, collector hatası
raporlanır.

### Geliştirme ve yayın

Go 1.26 veya üzeri gerekir. Bağımlılıklar `go.mod` ve `go.sum` içinde
sabitlenmiştir:

```sh
go test ./...
go vet ./...
go run .
```

Yerel çalıştırmada `API_TOKEN`, `TARGET_CONTAINERS` (veya `TARGET_PROJECT`)
ve `DOCKER_SOCKET` ayarlayın. Docker socket yoksa servis çalışmaya devam eder
ve container collector'ının kullanılamadığını bildirir.

Multi-stage Dockerfile, Linux AMD64 ve ARM64 için küçük `scratch` imajları
üretir. GitHub Actions, GHCR'ye `latest` veya sürüm etiketlerini yayımlamadan
önce testleri ve `go vet` kontrolünü çalıştırır. Compose örneğindeki host kökü
ve socket mount'ları Linux'a özeldir; Docker Desktop'a olduğu gibi
kopyalanmamalıdır.
