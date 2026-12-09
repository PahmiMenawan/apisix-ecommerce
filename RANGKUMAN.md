# Rangkuman Lab APISIX: E-commerce

APISIX 3.21, konfigurasi lewat Dashboard, frontend Vue, backend PHP (lama) dan Go (baru), database PostgreSQL.

## Daftar isi

0. [Gambaran besar](#0-gambaran-besar)
1. [Setup](#1-setup-tech-stack)
2. [Upstream dan Route](#2-upstream-dan-route)
3. [CORS](#3-cors)
4. [Consumer dan JWT](#4-consumer-dan-jwt)
5. [Load balancing dan canary](#5-load-balancing-dan-canary-9010)
6. [Prometheus dan response header](#6-prometheus-dan-custom-response-header)
7. [Circuit breaker](#7-circuit-breaker)
8. [Plugin Config dan ganti IP](#8-plugin-config-dan-ganti-ip-tanpa-restart)
9. [Service dan host](#9-service-dan-host)
10. [Custom plugin](#10-custom-plugin-payload-decoder)
11. [gRPC](#11-grpc)
12. [Aplikasi toko dengan database](#12-aplikasi-toko-dengan-database)
13. [Troubleshooting](#13-troubleshooting)

---

## 0. Gambaran besar

API Gateway adalah satu pintu masuk di depan semua backend. Urusan yang sama di setiap service (auth, CORS, metrik, pembagian trafik) dikerjakan sekali di gateway.

```
Vue :5173 ──► APISIX :9080 ──┬──► PHP :8001   (produk 90%, pesanan)
                             ├──► Go  :8002   (login, produk 10%)
                             └──► Go  :50051  (gRPC)
                   │                 │
                   │                 └──► PostgreSQL :5433
                   ├── konfigurasi disimpan di etcd
                   └── metrik :9091 ──► Prometheus :9090
```

### Objek utama APISIX

| Objek | Fungsi | Analogi |
|---|---|---|
| Route | aturan pencocokan request (URI, method, host) | definisi route |
| Upstream | daftar node backend dan cara membagi beban | daftar server |
| Plugin | logika yang dijalankan pada request/response | middleware |
| Consumer | identitas pemanggil API beserta kredensialnya | akun aplikasi klien |
| Plugin Config | kumpulan plugin yang dipakai bersama | middleware group |
| Service | upstream + plugin yang dipakai bersama | modul backend |
| Global Rule | plugin untuk semua request | global middleware |

### Urutan hidup sebuah request

1. APISIX mencari Route yang cocok. Tidak ada: `404 Route Not Found`.
2. Plugin dijalankan per fase (`rewrite`, `access`, lalu fase respons). Di dalam satu fase, angka `priority` lebih besar jalan lebih dulu.
3. Request diteruskan ke node Upstream.
4. Respons kembali melewati plugin (header, metrik, log).

---

## 1. Setup tech stack

| Komponen | Peran |
|---|---|
| Go | service baru |
| PHP | service lama |
| Node.js | Vue |
| Docker Desktop | APISIX, etcd, Prometheus, PostgreSQL |

**Poin penting**

- APISIX tidak menyimpan konfigurasi di file, melainkan di **etcd**. Karena itu perubahan di Dashboard langsung berlaku.
- `config.yaml` hanya untuk setelan dasar (Admin Key, port, daftar plugin). Mengubahnya butuh restart.
- Dashboard sudah tertanam di APISIX: `http://localhost:9180/ui/`.
- Dari dalam container, `localhost` berarti container itu sendiri. Untuk menjangkau Windows pakai `host.docker.internal`.

### Perintah setiap buka laptop

Buka Docker Desktop, lalu jalankan masing-masing (PHP, Go, Vue di terminal terpisah):

```powershell
docker compose -f $HOME\lab-apisix\docker\docker-compose.yml up -d
```

```powershell
php -S 0.0.0.0:8001 -t $HOME\lab-apisix\php-service
```

```powershell
go -C $HOME\lab-apisix\go-service run .
```

```powershell
npm --prefix $HOME\lab-apisix\e-commerce-front run dev
```

Jangan pakai `docker compose down -v`: opsi `-v` menghapus konfigurasi APISIX dan isi database.

---

## 2. Upstream dan Route

**Konsep.** Route menjawab "request mana", Upstream menjawab "dikirim ke mana".

**Konfigurasi**

| Upstream | Node |
|---|---|
| `php-legacy` | `host.docker.internal:8001` |
| `go-new` | `host.docker.internal:8002` |

Route `products`: URI `/api/products`, upstream `php-legacy`.

**Dipelajari:** mengganti upstream di route langsung mengubah backend yang menjawab, tanpa restart.

**Membaca error**

| Gejala | Artinya |
|---|---|
| `404 Route Not Found` | tidak ada route yang cocok (URI, method, atau host) |
| `502` | route cocok, tapi backend tidak bisa dihubungi |
| `504` | backend terlalu lama menjawab |

---

## 3. CORS

**Konsep.** Browser memblokir JavaScript dari origin A yang membaca respons origin B, kecuali B mengizinkan. Origin = protokol + host + port. `localhost:5173` dan `localhost:9080` berbeda origin.

**Preflight.** Untuk request dengan header seperti `Authorization`, browser mengirim `OPTIONS` lebih dulu. Maka:

- Route harus menerima method `OPTIONS`.
- Plugin `cors` menjawab preflight itu.

```json
{
  "allow_origins": "http://localhost:5173",
  "allow_methods": "GET,POST,PUT,DELETE,OPTIONS",
  "allow_headers": "Content-Type,Authorization",
  "max_age": 3600
}
```

Di lab ini akhirnya dipakai `"allow_origins": "*"`. Untuk produksi, sebutkan origin yang jelas.

**Catatan:** CORS hanya aturan browser. `curl` atau server lain tidak terpengaruh, jadi CORS bukan pengganti auth.

---

## 4. Consumer dan JWT

**Consumer** adalah identitas pemanggil API, bukan backend. Di lab ini Consumer `ecommerce-web` mewakili aplikasi web. Pembeli individual dibedakan lewat claim `sub` di token.

**Dari mana nilai-nilainya?** Semuanya kamu tentukan sendiri.

| Nilai | Ditulis di |
|---|---|
| `key` | credential Consumer dan Go (`jwtKey`) |
| `secret` | credential Consumer, Go (`jwtSecret`), dan `php-service/config.php` |
| token | dibuat Go saat login, disimpan Vue |

**Alur**

1. Vue mengirim email dan password ke `/api/login`.
2. Go memeriksa, lalu membuat token berisi `key`, `sub`, `exp`, ditandatangani dengan secret.
3. Vue mengirim `Authorization: Bearer <token>`.
4. `jwt-auth` membaca `key`, mencari Consumer, dan memeriksa tanda tangan.

**Konfigurasi**

- Consumer: plugin `jwt-auth` berisi `key` dan `secret`.
- Route terlindungi: `jwt-auth` dengan `{}`.
- Route `login`: tanpa `jwt-auth`.

| Pesan 401 | Penyebab |
|---|---|
| `Missing JWT token in request` | header tidak dikirim |
| `failed to verify jwt` | tanda tangan salah (secret beda) atau token kedaluwarsa. Detail ada di log |

JWT **tidak terenkripsi**. Isinya bisa dibaca siapa saja, jadi jangan taruh data rahasia.

---

## 5. Load balancing dan canary 90/10

**Skenario.** Service PHP sedang ditulis ulang ke Go. Sebagian kecil trafik dicoba dulu ke Go.

### Cara A: satu upstream, dua node

| Node | Weight |
|---|---|
| PHP :8001 | 9 |
| Go :8002 | 1 |

Kalau koneksi ke satu node gagal, APISIX mencoba node lain.

### Cara B: `traffic-split` (yang dipakai)

Upstream route = `php-legacy`, lalu:

```json
{
  "rules": [
    {
      "match": [ { "vars": [ ["http_x-canary", "==", "true"] ] } ],
      "weighted_upstreams": [ { "upstream_id": "<id go-new>", "weight": 1 } ]
    },
    {
      "weighted_upstreams": [
        { "upstream_id": "<id go-new>", "weight": 1 },
        { "weight": 9 }
      ]
    }
  ]
}
```

Aturan dibaca dari atas. Entri yang hanya berisi `weight` berarti upstream bawaan route.

| | Cara A | Cara B |
|---|---|---|
| Kesederhanaan | lebih sederhana | perlu plugin |
| Go mati | request dialihkan ke PHP | jatah Go gagal (502) |
| Aturan header/cookie | tidak bisa | bisa |
| Setelan timeout/health check per versi | bersama | terpisah |

**Syarat canary:** kedua service harus mengembalikan bentuk data yang sama.

---

## 6. Prometheus dan custom response header

### Aktifkan metrik

Global Rule dengan plugin `prometheus`:

```json
{ "prefer_name": true }
```

- Metrik mentah: `http://localhost:9091/apisix/prometheus/metrics`
- Prometheus: `http://localhost:9090`

| Metrik | Isi |
|---|---|
| `apisix_http_status` | jumlah respons per kode status, route, dan lain-lain |
| `apisix_http_latency` | latensi |
| `apisix_bandwidth` | byte masuk/keluar |

### Membedakan PHP dan Go

Label `node` hanya berisi IP, sedangkan kedua backend ada di IP yang sama. Solusinya label tambahan di `config.yaml`:

```yaml
plugin_attr:
  prometheus:
    metrics:
      http_status:
        extra_labels:
          - upstream_addr: $upstream_addr
```

```
sum by (upstream_addr) (increase(apisix_http_status[5m]))
```

Hindari label dengan nilai sangat beragam (URL lengkap, user ID), karena jumlah deret data membengkak.

### Custom response header

Plugin `response-rewrite`:

```json
{ "headers": { "set": { "X-Upstream-Addr": "$upstream_addr" } } }
```

- `set`: objek, menimpa header.
- `add`: **daftar string** `["Nama: nilai"]`.
- `remove`: daftar nama.

Agar JavaScript bisa membaca header itu, plugin `cors` yang berlaku di route harus punya `"expose_headers": "X-Upstream-Addr"`.

---

## 7. Circuit breaker

**Konsep.** Kalau backend terus gagal, gateway berhenti mengirim request untuk sementara dan langsung menjawab error. Backend sempat pulih, klien tidak menunggu lama.

Plugin `api-breaker`:

```json
{
  "break_response_code": 503,
  "unhealthy": { "http_statuses": [500, 503], "failures": 3 },
  "healthy": { "http_statuses": [200], "successes": 3 },
  "max_breaker_sec": 60
}
```

**Cara kerjanya (dari kode plugin di APISIX 3.21)**

- Hitungan disimpan per **host + URI**, bukan per upstream.
- Setiap 3 kegagalan membuka breaker. Lamanya 2, 4, 8 detik dan seterusnya, maksimal `max_breaker_sec`.
- Status normal kembali setelah 3 sukses **berturut-turut**. Satu kegagalan mengulang hitungan sukses.
- Hanya status dari upstream yang dihitung.

**Akibat pada canary.** Karena dihitung per URI, saat breaker terbuka, request PHP ke URI itu juga ditolak. Tapi dengan trafik gagal hanya 10%, biasanya ada cukup banyak sukses PHP di antara kegagalan Go untuk mereset hitungan, sehingga breaker jarang terbuka. Jadi `api-breaker` tidak cocok untuk menjaga canary berporsi kecil; pantau lewat metrik per `upstream_addr`.

**Latihan:** `http://localhost:8002/api/toggle-fail` membuat Go pura-pura rusak.

---

## 8. Plugin Config dan ganti IP tanpa restart

### Plugin Config (group middleware)

`secure-api` berisi `cors` + `jwt-auth`, dipakai route `products`, `orders`, `cart`.

- Mengubah Plugin Config langsung berdampak ke semua route pemakainya.
- Plugin yang sama di route **menimpa** versi Plugin Config (seluruh konfigurasinya, bukan digabung per field).

Urutan prioritas untuk plugin yang sama:

```
Consumer > Consumer Group > Route > Plugin Config > Service
```

Mekanisme pengelompokan lain: **Service** (dengan backend), **Global Rule** (semua request), **Consumer Group** (per kelompok pemanggil).

### Ganti IP tanpa restart

Alamat backend disimpan di Upstream, bukan di Route.

1. Tambahkan node baru.
2. Pastikan ia melayani.
3. Hapus node lama.

Untuk otomatis, pelajari **service discovery** (DNS, Consul, Nacos, Kubernetes).

---

## 9. Service dan host

### Service di APISIX

Paket upstream + plugin yang dirujuk route lewat `service_id`. **Opsional.**

### Route pindah dari Service A ke Service B

| Yang terjadi | |
|---|---|
| Backend | ikut Service B |
| Plugin dari Service A | tidak berlaku lagi |
| Plugin milik route sendiri | tetap ikut |
| Route lain | tidak terpengaruh |

**Risiko:** kalau auth menempel di Service A dan tidak ada di B, route menjadi terbuka.

### Kalau "host" berarti domain

Route punya field `hosts`. Dua route dengan host dan URI sama diterima Dashboard; yang `priority`-nya lebih besar menang.

### Beda dengan Kong

| | Kong | APISIX |
|---|---|---|
| Arti Service | definisi backend | paket upstream + plugin |
| Route tanpa Service | umumnya menempel ke Service | lazim |
| Grup plugin tanpa backend | tidak ada padanan langsung | Plugin Config |

**Service di dalam Service tidak bisa.** Untuk komposisi, route memakai `service_id` dan `plugin_config_id` sekaligus.

---

## 10. Custom plugin `payload-decoder`

```
Vue: AES-256-GCM → {"data":"base64"} → APISIX membuka → Go menerima JSON biasa
```

**File:** `docker/custom_plugins/apisix/plugins/payload-decoder.lua`

**Anatomi plugin APISIX**

| Bagian | Fungsi |
|---|---|
| `schema` | bentuk konfigurasi yang diisi di Dashboard |
| `priority` | urutan eksekusi |
| `check_schema` | validasi konfigurasi |
| fungsi fase (`rewrite`, `access`, `header_filter`, `body_filter`, `log`) | logikanya |

**Pemasangan**

1. `config.yaml`: `extra_lua_path: "/opt/custom/?.lua"`.
2. `config.yaml`: daftar `plugins`. Daftar ini **menggantikan** bawaan. Plugin yang tidak tercantum tidak aktif, termasuk auth.
3. `docker-compose.yml`: mount `./custom_plugins:/opt/custom:ro`.
4. Buat ulang container APISIX.
5. Pasang di route lewat Dashboard.

Setelah mengubah file `.lua`:

```powershell
docker compose -f $HOME\lab-apisix\docker\docker-compose.yml restart apisix
```

**Keamanan:** key ada di kode Vue, sehingga bisa dibaca siapa pun. Ini hanya penyamaran. Pengaman sebenarnya adalah HTTPS.

Alternatif lain: `serverless-pre-function` (Lua inline untuk prototipe) atau external plugin runner (menulis plugin dengan Go).

---

## 11. gRPC

| Kebutuhan | Bisa? | Caranya |
|---|---|---|
| gRPC → gRPC | ya | upstream scheme `grpc`, route `/paket.Service/*` |
| HTTP → gRPC | ya | `grpc-transcode` + Proto |
| gRPC-Web (browser) → gRPC | ya | `grpc-web` |
| gRPC → HTTP/REST | tidak ada plugin bawaan | buat service adapter |

Semua tersedia di APISIX open-source (Apache 2.0).

```json
{ "proto_id": "<id proto>", "service": "helloworld.Greeter", "method": "SayHello" }
```

```powershell
go -C $HOME\lab-apisix\go-grpc run ./server
```

```powershell
go -C $HOME\lab-apisix\go-grpc run ./client
```

---

## 12. Aplikasi toko dengan database

### Pembagian tugas

| Endpoint | Dilayani | Plugin di gateway |
|---|---|---|
| `POST /api/login` | Go | `cors`, `payload-decoder` |
| `GET /api/products?q=` | PHP 90%, Go 10% | `secure-api`, `traffic-split`, `api-breaker`, `response-rewrite` |
| `GET /api/orders` | PHP | `secure-api` |
| `POST /api/orders` | PHP | `secure-api` (route `orders` harus menerima `POST`) |

Pola ini disebut **strangler**: bagian lama dipindah ke service baru sedikit demi sedikit, klien tidak perlu tahu.

### Tabel

`users`, `products`, `orders`, `order_items`. Skema dan data contoh ada di `docker/db/init.sql`, dijalankan hanya saat database masih kosong.

### Hal yang perlu diperhatikan di kode

- **Raw query selalu berparameter** (`?` di PHP, `$1` di Go). Jangan menempel input user ke string SQL.
- **Password di-hash** dengan bcrypt.
- **Checkout memakai transaksi** dan `SELECT ... FOR UPDATE`, supaya stok tidak terjual dua kali.
- **Harga diambil dari database**, bukan dari browser.
- **PHP memeriksa JWT lagi**, karena port backend bisa diakses langsung. Di produksi, tutup akses langsung ke backend.

### Melihat isi database

```powershell
docker compose -f $HOME\lab-apisix\docker\docker-compose.yml exec db psql -U lab -d ecommerce
```

---

## 13. Troubleshooting

| Gejala | Cek |
|---|---|
| `port is already allocated` | ada stack lain memakai port itu: `docker ps` |
| Dashboard tidak bisa dibuka | `docker compose ps -a`, lalu `docker compose logs apisix` |
| APISIX `Exited` dengan error etcd | `up -d --force-recreate apisix` |
| `failed to verify jwt` | secret di Consumer, Go, dan PHP harus sama; login ulang |
| `Failed to fetch` di Vue | tab Network: preflight, CORS, atau method route |
| Checkout gagal | route `orders` harus punya `POST` |
| Header tidak terbaca di Vue | `expose_headers` di `cors` |
| Produk gagal hanya sesekali | service Go belum di-restart atau mode rusak aktif |
