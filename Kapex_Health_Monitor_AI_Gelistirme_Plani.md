# Kapex Health Monitor --- AI Geliştirme Talimatı

## 1. Görev

Mevcut `kapex_system_monitor` Go projesini, **Kapex Health Monitor**
adıyla kullanılacak, Docker Compose projelerinin yanına eklenen bağımsız
bir yardımcı servis (sidecar) haline getir.

Bu dosya, kod tabanını inceleyip gerekli değişiklikleri uygulayacak
kodlama ajanı için geliştirme şartnamesidir. Yalnızca öneri veya örnek
kod üretme: mevcut projeyi incele, planla, kodu uygula, test et ve
sonuçları raporla.

**Önemli:** Önce repository'deki mevcut kodu, dosya yapısını, Git
durumunu, Dockerfile'ı, Compose dosyalarını, GitHub Actions iş akışını
ve testleri incele. Mevcut çalışan özellikleri sebepsiz yere kaldırma.
Aşağıdaki hedeflerle çelişen mevcut davranışları tespit edip kontrollü
biçimde düzelt.

## 2. Ürün tanımı ve kesin mimari kararlar

Kapex Health Monitor, her Docker Compose projesinin yanında **ayrı bir
container** olarak çalışır.

-   Merkezi/tekil sunucu izleme servisi geliştirilmeyecek.
-   Her Compose projesi kendi Health Monitor örneğini çalıştırır.
-   Aynı Docker imajı farklı projelerde tekrar kullanılabilir.
-   Her örnek yalnızca kendi Compose projesine ait, yapılandırılmış
    hedef container'ları izler.
-   Her örnek ayrıca çalıştığı makinenin genel host kaynaklarını sunar.
-   Birden fazla Compose projesi aynı sunucuda çalışıyorsa her projenin
    Health Monitor örneği birbirinden bağımsızdır.
-   Health Monitor durursa ana uygulama çalışmaya devam etmelidir. Ana
    uygulama Health Monitor'e zorunlu bağımlı hale getirilmemelidir.
-   Servis ölçüm toplar ve REST API ile sunar. Veritabanı, kalıcı geçmiş
    veya dashboard bu projenin kapsamı değildir.
-   Ana uygulama Health Monitor API'sine Docker iç ağı üzerinden erişir.
-   Varsayılan container portu `8099` olacaktır. Host portuna yayınlamak
    zorunlu değildir.
-   API güvenliği için örnek başına ayrı token kullanılmalıdır.
-   Tek imaj AMD64 ve ARM64 mimarilerini desteklemelidir.

## 3. İlk yapılacak iş: mevcut projeyi denetle

Uygulamaya başlamadan önce aşağıdakileri kontrol et ve bulguları kısa
bir plan halinde belirle:

1.  `main.go` ve mevcut tüm Go kaynakları.
2.  `go.mod` ve `go.sum` bulunup bulunmadığı.
3.  Dockerfile ve docker-compose dosyaları.
4.  `.dockerignore`.
5.  `.github/workflows` altındaki GitHub Actions dosyaları.
6.  Mevcut endpoint'ler, JSON yanıtları ve konfigürasyonlar.
7.  Mevcut testler ve test kapsamı.
8.  Git çalışma ağacında kullanıcıya ait commit edilmemiş değişiklikler.

Commit edilmemiş kullanıcı değişikliklerini silme veya üzerine yazma.
Dosyaları yeniden düzenlerken mevcut API davranışlarını ve kullanılmakta
olan özellikleri korumaya çalış.

## 4. İşlevsel gereksinimler

### 4.1 Host kaynakları

Host collector mümkün olan yerlerde aşağıdaki verileri sağlamalıdır:

-   CPU kullanım yüzdesi ve mantıksal çekirdek sayısı.
-   RAM toplam, kullanılan, boş ve kullanım yüzdesi.
-   Sistemdeki disklerin listesi.
-   Her disk/partition için toplam, kullanılan, boş alan ve doluluk
    yüzdesi.
-   Ağ arayüzleri ve mümkünse RX/TX sayaçları.
-   Hostname.
-   İşletim sistemi adı, sürümü ve mimarisi.
-   Sistem uptime.

Disk listesini sabit bir disk adına göre oluşturma. Gerçek sistemden
keşfet. Sanal, geçici ve container'a ait mount noktalarını filtrelemek
için platforma uygun kurallar kullan; filtreleme nedeniyle gerçek
diskleri yanlışlıkla gizleme. Disk verisinde mount point, dosya sistemi
ve cihaz bilgisi mevcutsa döndür.

Host ölçümlerinin gerçekten fiziksel/ana işletim sistemine ait olup
olmadığını belirt. Docker Desktop ortamında container'ın gördüğü Linux
VM verisini Windows/macOS host verisiymiş gibi sunma.

### 4.2 Proje/container kaynakları

Health Monitor, aynı Compose projesindeki hedef container'ları ayrı ayrı
izleyebilmelidir:

-   Container adı ve ID'si.
-   Çalışma durumu.
-   CPU kullanım yüzdesi.
-   RAM kullanılan miktar ve kullanım yüzdesi.
-   RAM limiti; limit tanımsızsa bunu doğru biçimde belirt.
-   PID/süreç sayısı (güvenilir biçimde elde edilebiliyorsa).
-   Network RX/TX.
-   Block I/O okuma/yazma.
-   Restart sayısı (kaynakta güvenilir biçimde mevcutsa).

Bir Compose projesinde birden fazla servis bulunabilir. Örneğin ana
uygulama, veritabanı ve cache ayrı container'lardır. API bunları ayrı
kaynaklar olarak sunabilmelidir.

**Hedef container seçimi yapılandırılabilir olmalıdır.** Bir projedeki
tüm container'ları körlemesine izleme. En azından açık container
isimleri/ID'leri veya Compose proje/servis etiketleri ile hedef
belirleme desteği tasarla. Hangi yöntemin en güvenli ve taşınabilir
olduğunu mevcut kodu ve platform kısıtlarını inceleyerek seç;
yapılandırmayı dokümante et.

`WATCH_PIDS` gibi host PID listelerine dayalı bir çözümü tek başına
container keşfi olarak kullanma. Container PID namespace'leri ve farklı
Docker ortamları nedeniyle bu yaklaşım yeterli değildir.

### 4.3 Ölçüm davranışı

-   Ölçümler arka planda belirli bir aralıkla güncellenmeli; her HTTP
    isteği pahalı sistem taramasını baştan başlatmamalıdır.
-   Örnekleme aralığı environment variable ile yapılandırılabilmelidir.
-   API yanıtında ölçüm zamanı ve mümkünse veri tazeliği bulunmalıdır.
-   İlk ölçüm henüz hazır değilse belirsiz veya sıfır değer döndürmek
    yerine durum açıkça ifade edilmelidir.
-   Ölçüm hataları tüm servisi düşürmemeli; ilgili alanın/collector'ın
    hata durumu raporlanmalıdır.
-   Goroutine'ler ve HTTP server düzgün kapatılmalı; context
    cancellation ve graceful shutdown uygulanmalıdır.
-   Eşzamanlı erişimlerde data race olmamalıdır.

## 5. API tasarımı

Mevcut endpoint'leri inceleyip geriye dönük uyumluluğu mümkün olduğunca
koru. Yeni sürümlü API için aşağıdaki endpoint'leri uygula:

  ---------------------------------------------------------------------------------
  Method                  Endpoint                          Açıklama
  ----------------------- --------------------------------- -----------------------
  GET                     `/ping`                           Basit canlılık kontrolü

  GET                     `/health`                         Servis/collector sağlık
                                                            durumu

  GET                     `/api/v1/host`                    Host genel bilgileri ve
                                                            metrikleri

  GET                     `/api/v1/host/cpu`                Host CPU

  GET                     `/api/v1/host/memory`             Host RAM

  GET                     `/api/v1/host/disks`              Host diskleri

  GET                     `/api/v1/host/network`            Host ağ sayaçları

  GET                     `/api/v1/projects`                Bu Health Monitor
                                                            örneğinin izlediği
                                                            hedefler

  GET                     `/api/v1/projects/{id}`           Hedef container bilgisi

  GET                     `/api/v1/projects/{id}/metrics`   Hedef container
                                                            metrikleri

  GET                     `/api/v1/metrics`                 Host ve izlenen
                                                            container'ların
                                                            birleşik raporu
  ---------------------------------------------------------------------------------

`projects` terimi burada bu örneğin izlediği container hedeflerini ifade
edebilir; isimlendirme tutarlı ve dokümante edilmiş olmalıdır. Gerekirse
daha doğru bir kaynak adı (`containers`) seç ve tüm API'de aynı
yaklaşımı kullan.

JSON modellerinde: - Birimler açık olmalı. Bellek ve disk için byte
değerleri kullan; yüzdeleri ayrı alanlarda döndür. - `null`, bilinmeyen,
desteklenmeyen ve sıfır değerlerini birbirinden ayır. - Yanıta
`timestamp` ve veri kaynağı/platform bilgisi ekle. - Hata yanıtları
tutarlı bir JSON şemasına sahip olsun. - API sözleşmesini README'de
örnek JSON'larla açıkla.

Örnek birleşik yanıt (şema örneğidir, birebir sabit değerler değildir):

``` json
{
  "timestamp": "2026-12-02T18:00:00Z",
  "host": {
    "source": "native-linux",
    "cpu": {
      "usage_percent": 34.5,
      "logical_cores": 8
    },
    "memory": {
      "total_bytes": 17179869184,
      "used_bytes": 8589934592,
      "usage_percent": 50
    },
    "disks": []
  },
  "containers": [
    {
      "id": "container-id",
      "name": "kapex-drive",
      "status": "running",
      "cpu_usage_percent": 12.4,
      "memory_used_bytes": 536870912,
      "memory_limit_bytes": 2147483648
    }
  ]
}
```

## 6. Güvenlik

-   API token doğrulaması ekle. Token environment variable üzerinden
    verilsin.
-   Token tanımlı değilse varsayılan olarak güvenli davran: üretim
    modunda korumasız API'yi sessizce açma. Geliştirme modu için açıkça
    belgelenmiş ayrı bir seçenek olabilir.
-   Token karşılaştırmasını sabit zamanlı karşılaştırma ile yap.
-   Token'ı loglara, hata mesajlarına veya API yanıtlarına yazma.
-   CORS'u varsayılan olarak `*` yapma. Gerekli değilse CORS kapalı
    olsun; gerekiyorsa izin verilen origin'ler yapılandırılabilsin.
-   API'yi varsayılan olarak host'un tüm arayüzlerine yayınlamayı
    Compose örneğinde önerme. Docker iç ağı üzerinden erişimi esas al.
-   Docker socket erişimi çok yüksek yetki sağlar. Mecbur kalınmadıkça
    `/var/run/docker.sock` bağlama. Kullanılacaksa neden gerekli
    olduğunu, salt okunur socket mount'un gerçek anlamda yeterli
    güvenlik sağlamadığını ve risklerini dokümante et. Salt okunur bind
    mount'un Docker API üzerinden mutasyon yetkisini otomatik olarak
    engellemediğini unutma.
-   Host `/proc`, `/sys` ve cgroup mount'larını yalnızca gerekli
    olduğunda ve salt okunur bağla.
-   Host kök dizinini (`/:/host`) bağlamak güçlü bir erişimdir. Bunu
    zorunlu ve risksizmiş gibi sunma; gerekli minimum mount'ları belirle
    ve güvenlik etkisini dokümante et.
-   Container root olarak çalışmak zorunda değilse non-root kullanıcı
    kullan. Gerekli izinler nedeniyle root gerekiyorsa gerekçesini
    açıkla.

## 7. İşletim sistemi ve Docker ortamları

Hedef işletim sistemleri Linux, Windows ve macOS'tur; ancak ölçümün
kaynağı doğru raporlanmalıdır.

-   Linux Docker: Host `/proc`, `/sys`, cgroup ve disk bilgilerini
    platforma uygun, salt okunur erişimle al.
-   Windows/macOS Docker Desktop: Container içindeki Linux VM
    metriklerini fiziksel Windows/macOS host metrikleri diye etiketleme.
    Gerçek host metrikleri Docker container içinden güvenilir biçimde
    alınamıyorsa bu kısıtı açıkça bildir ve native host agent
    alternatifi tasarla.
-   Windows/macOS'ta container metrikleri Docker Desktop'ın sunduğu
    mekanizmaya bağlıdır; desteklenmeyen özellikleri varmış gibi
    gösterme.
-   Go build tag ve platforma özel dosyalarla collector'ları ayır.
-   Derleme hedefi desteklenmeyen platformda başarısızsa bunun nedenini
    açıkça belirt.

İlk teslimatta Linux + Docker ortamını tam ve test edilmiş şekilde
çalışır hale getir. Windows/macOS için yanlış veri vermeyen, açıkça
`unsupported` veya `virtualized` kaynak durumu bildiren güvenli davranış
sağla. Gerçek host desteği sonraki geliştirme adımı olabilir.

## 8. Go proje yapısı

Mevcut kodu inceleyerek uygun bir modüler yapı oluştur. Örnek:

``` text
cmd/
  server/
    main.go
internal/
  api/
    handlers/
    middleware/
  collector/
    host/
    container/
  config/
  models/
  service/
Dockerfile
docker-compose.yml
go.mod
go.sum
README.md
```

Bu yapı zorunlu bir dosya listesi değildir. Basit projede gereksiz
soyutlama üretme; ancak HTTP katmanı, collector, konfigürasyon ve veri
modellerini birbirinden ayır.

Go bağımlılıklarını Docker build sırasında gelişigüzel çözümleme.
`go.mod` ve `go.sum` repository'de bulunmalı ve sürüm kontrolüne
eklenmelidir. Bağımlılıkları projenin Go sürümüyle uyumlu sabitle.
Kullanılan `gopsutil` sürümünün gerektirdiği Go sürümünü kontrol et;
mevcut build ortamında gereken sürümün altına düşme.

## 9. Docker imajı ve Compose

-   Multi-stage Docker build kullan.
-   Mümkünse küçük, güvenli runtime imajı üret.
-   `linux/amd64` ve `linux/arm64` build'lerini doğrula.
-   Runtime imajında uygulamanın ihtiyaç duyduğu sertifika veya sistem
    dosyaları varsa bunları dahil et.
-   Healthcheck gerçekten çalışan bir endpoint veya uygulama kontrolü
    kullansın.
-   `scratch` kullanılıyorsa shell bulunmadığını hesaba kat; shell
    komutu gerektiren HEALTHCHECK yazma.
-   Compose örneği bir ana uygulama ve Health Monitor içersin.
-   Health Monitor ana uygulamaya `depends_on` ile zorunlu bağımlı
    yapılmasın.
-   İki servis aynı özel Docker ağına bağlansın.
-   Host portu yayınlama varsayılan olmasın; gerekiyorsa kullanıcı
    açıkça eklesin.
-   `PROJECT_ID`, token ve örnekleme aralığı gibi ayarlar environment
    variable ile verilsin.
-   Host ve cgroup mount'ları yalnızca platforma uygun Compose örneğinde
    yer alsın.

Örnek environment variable isimleri (uygun gördüğün şekilde
iyileştirebilirsin):

-   `PORT=8099`
-   `PROJECT_ID=kapex-drive`
-   `API_TOKEN`
-   `SAMPLE_INTERVAL=2s`
-   `TARGET_CONTAINERS`
-   `HOST_ROOT`

## 10. GitHub Actions ve GHCR

Mevcut `.github/workflows` dosyalarını incele. Çalışan workflow'u
gereksiz yere değiştirme.

-   `main` branch push'unda `latest` imajını üret.
-   `v*` semver tag'lerinde sürüm etiketleri üret.
-   GHCR'ye yayınla.
-   `linux/amd64` ve `linux/arm64` multi-platform build yap.
-   Build cache kullan.
-   `go test ./...` ve mümkünse `go vet ./...` çalıştırılmadan image
    yayınlanmasın.
-   Workflow izinlerini minimumda tut.
-   Build başarısız olursa push yapılmamalı.

Beklenen imaj adı: `ghcr.io/kapex25/kapex_health_monitor` (repository
owner farklıysa gerçek GitHub owner'ı kullan).

## 11. Test ve kabul kriterleri

Aşağıdakileri otomatik testlerle doğrula:

1.  `go test ./...` başarılı.
2.  `go vet ./...` başarılı veya mevcut koddan kaynaklanan istisnalar
    raporlanmış.
3.  Config eksik/hatalı değerleri doğru ele alıyor.
4.  Token olmadan korumalı endpoint'lere erişim reddediliyor.
5.  Geçerli token ile erişim başarılı.
6.  `/ping` ve `/health` beklenen yanıtı veriyor.
7.  JSON yanıtları geçerli ve birimleri açık.
8.  Host collector hata verse bile HTTP server ayakta kalıyor ve hata
    durumunu bildiriyor.
9.  Container bulunamadığında sahte sıfır metrik yerine anlaşılır durum
    dönüyor.
10. Birden fazla hedef container ayrı ayrı raporlanıyor.
11. Ölçüm cache'i eşzamanlı isteklerde data race üretmiyor.
12. Linux AMD64 ve ARM64 Docker image build'i başarılı.
13. Compose örneği doğrulanabiliyor.
14. Windows/macOS Docker Desktop ortamlarında host VM verisi yanlışlıkla
    gerçek host verisi diye etiketlenmiyor.

Donanım veya Docker ortamı bulunmadığı için bir test çalıştırılamıyorsa
testin atlandığını ve nedenini açıkça belirt; başarılıymış gibi
gösterme.

## 12. Dokümantasyon

README'yi güncelle ve şunları açıkla:

-   Projenin ne olduğu ve sidecar mimarisi.
-   Her Compose projesine nasıl ekleneceği.
-   GHCR imajını çekme ve kullanma.
-   Environment variable tablosu.
-   Örnek Compose yapılandırması.
-   API endpoint listesi ve örnek yanıtlar.
-   Token üretimi ve kullanımı.
-   Linux host mount/cgroup gereksinimleri ve güvenlik riskleri.
-   Windows/macOS Docker Desktop kısıtları.
-   AMD64/ARM64 desteği.
-   Yerel geliştirme ve test komutları.

## 13. Uygulama yöntemi ve teslim

İşi şu sırayla yap:

1.  Repository'yi incele ve kısa bir uygulama planı çıkar.
2.  Riskli mimari kararları ve mevcut kodla çakışmaları tespit et.
3.  Modüler yapıyı oluştur.
4.  Host collector'ı uygula.
5.  Container collector'ı uygula.
6.  API, token ve konfigürasyonu uygula.
7.  Dockerfile, Compose ve GitHub Actions'ı düzenle.
8.  Testleri ekle ve çalıştır.
9.  README'yi güncelle.
10. Son durumda değişen dosyaları ve test sonuçlarını raporla.

**Kullanıcı onayı olmadan Git commit veya push yapma.** Secret, token
veya gerçek erişim anahtarı üretip repository'ye yazma. Var olan
secret'ları görüntülemeye veya loglamaya çalışma.

### Son rapor formatı

İş bittiğinde şu başlıklarla rapor ver:

-   Tamamlanan işler
-   Değiştirilen/eklenen dosyalar
-   Uygulanan mimari kararlar
-   Çalıştırılan testler ve sonuçları
-   Çalıştırılamayan testler ve nedenleri
-   Docker build sonucu
-   Bilinen kısıtlar ve güvenlik notları
-   Kullanıcının yapması gereken manuel adımlar

**Başarı ölçütü:** Bu repository, herhangi bir Docker Compose projesine
eklenebilen, yalnızca o projenin yapılandırılmış container'larını ve
bulunduğu host'un güvenilir biçimde erişilebilen sistem kaynaklarını
izleyen, güvenli ve belgelenmiş bir Kapex Health Monitor sidecar servisi
haline gelmelidir.
