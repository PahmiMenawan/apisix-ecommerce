# Struktur Baru: Auth, Product, Checkout

## Peta

| Upstream | Bahasa | Port | Endpoint |
|---|---|---|---|
| `auth` | PHP | 8011 | `POST /api/login`, `GET /api/me` |
| `product` | PHP (bobot 9) + Go (bobot 1) | 8012, 8013 | `GET /api/products` |
| `checkout` | Go | 8014 | `GET /api/orders`, `POST /api/orders` |

```
                     ┌─ route auth-login ──────┐
                     │  route auth-me ─────────┴─► auth-service ─────► upstream auth ─────► PHP :8011
Vue ──► APISIX :9080 ┤
                     │  route product-list ──────► product-service ──► upstream product ─┬► PHP :8012 (90%)
                     │                                                                   └► Go  :8013 (10%)
                     └─ route checkout-orders ───► checkout-service ─► upstream checkout ► Go  :8014
```

## Alur satu request

Contoh: `GET /api/products` membawa token.

```
Client
  │  GET /api/products   Authorization: Bearer <token>
  ▼
1. ROUTE      cocokkan URI + method            -> product-list   (tidak cocok: 404)
2. GABUNG     plugin route + plugin service (+ upstream milik service)
3. AUTH       cors, lalu jwt-auth: baca claim "key" di token,
              cari CONSUMER-nya, cek tanda tangan               (gagal: 401)
4. CONSUMER   plugin milik consumer ikut aktif, mis. limit-count (habis: 429)
5. PENJAGA    api-breaker (sedang terbuka: 503)
              payload-decoder hanya di auth-login
6. UPSTREAM   load balancer memilih satu node (PHP atau Go)
7. BACKEND    menerima request + header X-Consumer-Username
  │
  ▼
8. RESPONSE   response-rewrite menambah X-Upstream-Addr, cors menambah header CORS
9. LOG        prometheus mencatat
  ▼
Client
```

**Service bukan perhentian di jaringan.** Request tidak "dikirim ke Service". Service hanya kumpulan setelan yang digabungkan ke Route pada langkah 2. Jadi secara jaringan tetap: Route → Upstream → node.

## Service vs Upstream vs Route

| Objek | Menjawab | Contoh |
|---|---|---|
| Route | request mana? | `GET /api/me` |
| Service | setelan bersama apa untuk kelompok route ini? | CORS + upstream auth |
| Upstream | dikirim ke server mana, dibagi bagaimana? | PHP 9, Go 1 |

Gunanya Service terlihat di `auth-service`: dua route (`auth-login`, `auth-me`) memakai CORS dan upstream yang sama, cukup ditulis sekali. `jwt-auth` tidak ditaruh di `auth-service` karena login harus terbuka, jadi dipasang di route `auth-me` saja.

---

## Langkah di Dashboard

### 0. Nyalakan backend

```powershell
& "$HOME\lab-apisix\services\start-services.cmd"
```

Docker (APISIX, database, Prometheus) tetap seperti biasa.

### 1. Upstream (3 buah, Type: roundrobin)

| Name | Host | Port | Weight |
|---|---|---|---|
| `auth` | `host.docker.internal` | 8011 | 1 |
| `product` | `host.docker.internal` | 8012 | 9 |
|  | `host.docker.internal` | 8013 | 1 |
| `checkout` | `host.docker.internal` | 8014 | 1 |

### 2. Consumer

`ecommerce-web` sudah ada, biarkan. Buat satu lagi, username `ecommerce-mobile`, dengan dua plugin:

`jwt-auth` (`secret` disalin dari baris `mobile` di `services/auth/config.php`):

```json
{ "key": "ecommerce-mobile", "secret": "<salin dari config.php>" }
```

`limit-count`:

```json
{ "count": 5, "time_window": 60, "rejected_code": 429 }
```

### 3. Service (3 buah, kolom Hosts dikosongkan)

Plugin `cors` yang sama dipakai di ketiganya:

```json
{ "allow_origins": "*", "allow_methods": "*", "allow_headers": "*", "expose_headers": "X-Upstream-Addr" }
```

| Name | Upstream | Plugin |
|---|---|---|
| `auth-service` | `auth` | `cors` |
| `product-service` | `product` | `cors`, `jwt-auth`, `response-rewrite` |
| `checkout-service` | `checkout` | `cors`, `jwt-auth` |

`jwt-auth` di Service/Route diisi `{}`.

`response-rewrite`:

```json
{ "headers": { "add": ["X-Upstream-Addr: $upstream_addr"] } }
```

### 4. Matikan route lama

Ubah Status route `products`, `login`, dan `orders` menjadi **Disabled**. URI-nya sama dengan route baru, jadi tidak boleh aktif bersamaan. Karena hanya dimatikan, kamu bisa kembali kapan saja.

### 5. Route (4 buah, pilih Service, kolom Upstream dikosongkan)

| Name | URI | Methods | Service | Plugin tambahan |
|---|---|---|---|---|
| `auth-login` | `/api/login` | POST, OPTIONS | `auth-service` | `payload-decoder` |
| `auth-me` | `/api/me` | GET, OPTIONS | `auth-service` | `jwt-auth` `{}` |
| `product-list` | `/api/products` | GET, OPTIONS | `product-service` | `api-breaker` |
| `checkout-orders` | `/api/orders` | GET, POST, OPTIONS | `checkout-service` | tidak ada |

`payload-decoder`: `key` sama dengan `PAYLOAD_KEY` di `e-commerce-front/src/api.js`.

`api-breaker`:

```json
{ "break_response_code": 503, "max_breaker_sec": 30,
  "unhealthy": { "http_statuses": [500], "failures": 3 },
  "healthy": { "successes": 3 } }
```

---

## Cara melihat hasilnya (di UI Vue)

### Consumer

Consumer = **aplikasi** pemanggil, bukan orang yang login.

1. Login pilih **Web**, buka Panel Lab, klik **Cek identitas**: consumer `ecommerce-web`.
2. Logout, login pilih **Mobile**, cek lagi: consumer `ecommerce-mobile`, user-nya tetap sama.
3. Masih sebagai Mobile, klik **50 request**: hanya beberapa yang lolos, sisanya `HTTP 429`.
4. Login lagi sebagai Web: tetap lancar.

Kuota 5 per 60 detik itu milik consumer, dipakai bersama oleh semua route (termasuk `/api/me`).

Pilihan Web/Mobile di form login hanya untuk latihan. Di aplikasi nyata, pengguna tidak boleh memilih sendiri consumer-nya.

### Load balancing

Panel Lab (sebagai Web) → **50 request**: kira-kira 45 `php-legacy` dan 5 `go-new`.

### Circuit breaker

Dengan bobot 9:1, mode rusak Go **tidak akan** membuka breaker: sukses dari PHP terus mereset hitungan gagal. Untuk melihatnya:

1. Di upstream `product`, ubah sementara weight PHP (8012) menjadi `0`.
2. Panel Lab → nyalakan mode rusak Go → **50 request**: tiga `500`, lalu `503`.
3. Matikan mode rusak, kembalikan weight PHP ke `9`.

---

Catatan lama (`RANGKUMAN.md`, `catatan/`) masih memakai struktur sebelumnya. Folder `php-service` dan `go-service` tidak diubah.
