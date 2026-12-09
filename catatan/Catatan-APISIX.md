# Catatan Belajar API Gateway dengan Apache APISIX

Studi kasus: e-commerce dengan frontend Vue, service lama (PHP), dan service baru (Go).

> Catatan ini berfokus pada **pemahaman konsep**. Langkah konfigurasi lengkap ada di RANGKUMAN.md.

| Tahap | Topik | Pertanyaan yang dijawab |
|---|---|---|
| 1 | Fondasi | Apa itu API Gateway? |
| 2 | Route dan Upstream | Request dikirim ke mana? |
| 3 | CORS | Kenapa browser memblokir? |
| 4 | Consumer dan JWT | Siapa yang memanggil? |
| 5 | Load balancing dan traffic split | Bagaimana trafik dibagi? |
| 6 | Prometheus | Apa yang sedang terjadi? |
| 7 | Circuit breaker | Bagaimana kalau backend rusak? |
| 8 | Plugin Config dan perubahan dinamis | Bagaimana merapikan dan mengubah tanpa restart? |
| 9 | Service | Apa bedanya dengan objek lain? |
| 10 | Custom plugin | Bagaimana kalau plugin bawaan tidak cukup? |
| 11 | gRPC | Bagaimana dengan protokol selain REST? |

---

## Tahap 1: Fondasi API Gateway

### Apa itu API Gateway?

API Gateway adalah **satu pintu masuk** di depan semua service backend. Klien hanya mengenal alamat gateway, tidak perlu tahu ada berapa service di belakangnya.

**Analogi:** resepsionis gedung. Tamu tidak langsung masuk ke ruangan mana pun. Resepsionis memeriksa identitas, mencatat kunjungan, lalu mengarahkan ke ruangan yang tepat.

### Kenapa dibutuhkan?

Tanpa gateway, setiap service harus mengurus sendiri hal yang sama:

| Urusan | Tanpa gateway | Dengan gateway |
|---|---|---|
| Autentikasi | diulang di PHP dan Go | sekali di APISIX |
| CORS | diulang di tiap service | sekali di APISIX |
| Metrik | format berbeda-beda | seragam |
| Pindah backend | frontend harus diubah | frontend tidak tahu apa-apa |

### Komponen APISIX

- **Data plane:** yang melayani trafik (port 9080).
- **Admin API dan Dashboard:** yang mengatur konfigurasi (port 9180).
- **etcd:** tempat konfigurasi disimpan. APISIX mengawasi etcd, sehingga perubahan berlaku seketika.

### Dua jenis konfigurasi

| | `config.yaml` | Dashboard (etcd) |
|---|---|---|
| Isi | port, Admin Key, daftar plugin | route, upstream, consumer, plugin |
| Berlaku setelah | restart | langsung |

---

## Tahap 2: Route dan Upstream

### Route

Aturan untuk **mengenali request**: berdasarkan URI, method, host, atau header.

### Upstream

Daftar **server tujuan** (node), beserta cara membagi beban di antaranya. Satu node terdiri dari host, port, dan weight.

```
Request  ──►  Route (cocok?)  ──►  Upstream  ──►  Node backend
```

### Kenapa dipisah?

Satu upstream bisa dipakai banyak route. Kalau alamat server berubah, cukup edit upstream, tidak perlu mengedit route satu per satu.

### Membaca kode error

| Kode | Arti | Periksa |
|---|---|---|
| 404 Route Not Found | tidak ada route yang cocok | URI, method, host |
| 502 | backend tidak bisa dihubungi | backend hidup? host dan port benar? |
| 503 | layanan tidak tersedia | circuit breaker atau tidak ada node sehat |
| 504 | backend terlalu lama | performa backend, timeout |

---

## Tahap 3: CORS

### Masalahnya

Browser punya aturan **Same-Origin Policy**: JavaScript dari satu origin tidak boleh membaca respons origin lain, kecuali diizinkan.

**Origin = protokol + host + port.**

| Alamat | Dibanding `http://localhost:5173` |
|---|---|
| `http://localhost:9080` | beda (port) |
| `http://127.0.0.1:5173` | beda (host) |
| `https://localhost:5173` | beda (protokol) |

### Preflight

Untuk request yang "tidak sederhana" (misalnya membawa header `Authorization`), browser lebih dulu bertanya dengan method `OPTIONS`: *"Boleh tidak aku kirim request ini?"*

```
Browser ──OPTIONS──► APISIX      "boleh GET dengan Authorization?"
Browser ◄──200────── APISIX      "boleh"
Browser ──GET──────► APISIX ──► backend
```

### Yang sering keliru

- CORS **bukan pengaman**. Postman atau curl tidak peduli CORS. Pengaman tetap autentikasi.
- Preflight tidak membawa token. Plugin `cors` (priority 4000) jalan sebelum `jwt-auth` (priority 2510), sehingga preflight tidak ditolak 401.
- Header respons khusus tidak bisa dibaca JavaScript kecuali disebut di `expose_headers`.

---

## Tahap 4: Consumer dan JWT

### Apa itu Consumer?

Consumer adalah **identitas pihak yang memanggil API**. Bukan backend, bukan route.

Contoh Consumer: aplikasi web, aplikasi mobile, partner pembayaran, tim internal.

**Analogi:** kartu akses gedung. Kartunya (credential) membuktikan siapa kamu, dan dari situ bisa ditentukan apa yang boleh kamu lakukan.

### Consumer bukan User

| | Consumer | User |
|---|---|---|
| Mewakili | aplikasi atau klien API | orang yang login |
| Disimpan di | APISIX | database aplikasi |
| Jumlah | sedikit | bisa ribuan |
| Contoh di lab | `ecommerce-web` | `user@test.com` |

User dibedakan lewat claim `sub` di dalam token.

### Apa gunanya Consumer?

- Menyimpan kredensial (`jwt-auth`, `key-auth`, `basic-auth`).
- Memberi aturan berbeda per pemanggil, misalnya partner A dibatasi 100 request per menit (`limit-count`).
- Membatasi route tertentu hanya untuk Consumer tertentu (`consumer-restriction`).
- Memisahkan metrik per pemanggil.

### Apa itu JWT?

Token berisi tiga bagian yang dipisah titik:

```
header . payload . signature
```

| Bagian | Isi |
|---|---|
| header | algoritma, misalnya HS256 |
| payload | data (claim): `key`, `sub`, `exp` |
| signature | tanda tangan dari header + payload memakai secret |

**Penting:** payload hanya di-encode, **tidak dienkripsi**. Siapa pun bisa membacanya. Yang dijamin signature adalah isinya **tidak bisa diubah** tanpa ketahuan.

### Alur di lab

```
1. Vue ──email+password──► APISIX ──► Go
2. Go cek database, buat token (ditandatangani secret)
3. Vue ──token──► APISIX
4. APISIX baca claim "key" ──► cari Consumer ──► cek signature
5. Cocok: diteruskan. Tidak cocok: 401
```

Go dan APISIX tidak saling bertanya. Keduanya cukup memegang secret yang sama.

### Authentication vs Authorization

- **Authentication:** siapa kamu? (dikerjakan `jwt-auth`)
- **Authorization:** boleh melakukan apa? Misalnya "hanya boleh melihat pesanan sendiri". Ini tetap tugas backend.

---

## Tahap 5: Load Balancing dan Traffic Split

### Load balancing

Membagi request ke beberapa server **yang setara** (isi aplikasinya sama), supaya beban tidak menumpuk di satu server.

| Algoritma | Cara memilih |
|---|---|
| `roundrobin` | bergiliran, sesuai weight |
| `chash` | hash dari nilai tertentu, klien yang sama ke node yang sama |
| `least_conn` | node dengan koneksi aktif paling sedikit |
| `ewma` | node dengan respons paling cepat belakangan ini |

### Traffic split

Memilih **upstream mana** yang dipakai berdasarkan aturan atau persentase. Tujuannya mengendalikan rilis, bukan meratakan beban.

### Perbedaannya

| | Load balancing | Traffic split |
|---|---|---|
| Pertanyaan | server mana yang mengerjakan? | versi mana yang dipakai? |
| Target | node dalam satu upstream | antar upstream |
| Isi server | sama | boleh berbeda |
| Berdasarkan | algoritma dan weight | weight, header, cookie, argumen |
| Tujuan | kapasitas dan ketersediaan | canary, blue-green, A/B testing |
| Kalau tujuan mati | dicoba node lain | jatah ke upstream itu gagal |

> Keduanya bisa dipakai bersamaan: `traffic-split` memilih upstream, lalu load balancing memilih node di dalamnya.

### Strategi rilis

| Strategi | Cara |
|---|---|
| Canary | sebagian kecil trafik ke versi baru, dinaikkan bertahap |
| Blue-green | dua lingkungan lengkap, pindah 100% sekaligus |
| A/B testing | kelompok pengguna berbeda mendapat versi berbeda |

### Kasus di lab

PHP ditulis ulang ke Go. 90% tetap ke PHP, 10% ke Go. Header `X-Canary: true` selalu ke Go, cocok untuk tim penguji.

Syaratnya: PHP dan Go harus mengembalikan **bentuk data yang sama**.

---

## Tahap 6: Prometheus

### Apa itu Prometheus?

Sistem pengumpul dan penyimpan **metrik** (angka yang berubah seiring waktu).

### Cara kerja: pull

Prometheus yang **mengambil** data secara berkala, bukan APISIX yang mengirim.

```
APISIX menyediakan /apisix/prometheus/metrics
                 ▲
                 │ diambil tiap 5 detik
            Prometheus ──► Grafana (grafik, opsional)
```

### Log vs Metrik

| | Log | Metrik |
|---|---|---|
| Bentuk | catatan per kejadian | angka teragregasi |
| Menjawab | "apa yang terjadi pada request ini?" | "berapa persen request gagal?" |

### Jenis metrik

| Jenis | Sifat | Contoh |
|---|---|---|
| Counter | hanya naik | `apisix_http_status` |
| Gauge | naik turun | jumlah koneksi aktif |
| Histogram | sebaran nilai | `apisix_http_latency` |

### Label

Penanda untuk memilah angka, misalnya `route`, `code`, `consumer`, `upstream_addr`. Di lab, `upstream_addr` ditambahkan supaya PHP (8001) dan Go (8002) bisa dibedakan.

### Query yang berguna

Jumlah request per kode status, 5 menit terakhir:

```
sum by (code) (increase(apisix_http_status[5m]))
```

Request per detik per route:

```
sum by (route) (rate(apisix_http_status[1m]))
```

Latensi p95 (95% request lebih cepat dari angka ini, satuan milidetik):

```
histogram_quantile(0.95, sum by (le) (rate(apisix_http_latency_bucket{type="request"}[5m])))
```

### Custom response header

Plugin `response-rewrite` menambah header ke respons. Gunanya untuk **debugging per request** di tab Network, sedangkan Prometheus untuk **gambaran keseluruhan**.

---

## Tahap 7: Circuit Breaker

### Masalahnya

Backend sedang rusak, tapi request terus dikirim. Akibatnya klien menunggu lama, dan backend makin sulit pulih.

**Analogi:** MCB listrik. Saat ada korsleting, aliran diputus supaya kerusakan tidak meluas.

### Tiga keadaan (konsep umum)

| Keadaan | Perilaku |
|---|---|
| Closed | normal, request diteruskan |
| Open | request langsung ditolak |
| Half-open | mencoba lagi untuk melihat sudah pulih belum |

### Di APISIX (`api-breaker`)

- Setiap 3 kegagalan, breaker terbuka dan APISIX menjawab 503.
- Lama terbuka bertambah: 2, 4, 8 detik, sampai batas maksimal.
- Setelah waktunya habis, request diteruskan lagi.
- 3 sukses berturut-turut mengembalikan keadaan normal.
- Dihitung per **host + URI**, bukan per upstream.

### Circuit breaker vs Health check

| | Circuit breaker | Health check |
|---|---|---|
| Dipasang di | route (plugin) | upstream |
| Yang diputus | URI tersebut | node yang sakit saja |
| Klien menerima | error cepat | tetap dilayani node lain |

### Pelajaran dari canary

Kalau yang rusak hanya jalur 10%, sukses dari jalur 90% sering mereset hitungan, sehingga breaker jarang terbuka. Dan saat terbuka, request ke jalur sehat ikut ditolak. Pantau canary lewat metrik.

---

## Tahap 8: Plugin Config dan Perubahan Dinamis

### Plugin Config

Kumpulan plugin yang diberi nama dan dipakai banyak route. Mirip **middleware group** di Laravel.

```php
// Laravel
Route::middleware('secure-api')->group(function () { ... });
```

Di APISIX: setiap route mengisi `plugin_config_id`.

### Empat cara mengelompokkan plugin

| Cara | Berlaku untuk | Contoh |
|---|---|---|
| Global Rule | semua request | metrik |
| Plugin Config | route yang memilihnya | CORS + auth |
| Service | route dalam Service itu | aturan satu modul backend |
| Consumer Group | kelompok pemanggil | paket gratis vs premium |

### Kalau plugin yang sama ada di beberapa tempat

```
Consumer > Consumer Group > Route > Plugin Config > Service
```

Yang prioritasnya lebih tinggi **menimpa seluruh konfigurasi** plugin itu.

### Ganti IP tanpa restart

Karena alamat ada di Upstream dan konfigurasi ada di etcd:

1. Tambahkan node baru.
2. Pastikan melayani.
3. Hapus node lama.

**Service discovery** mengotomatiskan hal ini: daftar node diambil dari DNS, Consul, Nacos, atau Kubernetes.

---

## Tahap 9: Service

### Apa itu Service di APISIX?

Paket **upstream + plugin** yang dipakai bersama beberapa route. Sifatnya opsional.

### Kapan dipakai?

Saat banyak route menuju backend yang sama dengan aturan yang sama, misalnya semua route modul pembayaran.

### Upstream vs Plugin Config vs Service

| | Backend | Plugin |
|---|---|---|
| Upstream | ya | tidak |
| Plugin Config | tidak | ya |
| Service | ya | ya |

### APISIX vs Kong

| | Kong | APISIX |
|---|---|---|
| Service adalah | definisi backend | paket upstream + plugin |
| Hubungan dengan Route | Route umumnya menempel pada Service | Route bisa berdiri sendiri |

### Tanya jawab

**Bisakah route dibuat tanpa Service?** Bisa, itu yang dipakai di lab.

**Bisakah Service di dalam Service?** Tidak.

**Route pindah dari Service A ke B?** Backend dan plugin ikut B. Plugin milik route tetap. Hati-hati kalau auth hanya ada di A.

**Dua route punya host dan URI sama?** Yang `priority`-nya lebih tinggi menang.

---

## Tahap 10: Custom Plugin

### Kapan perlu?

Saat kebutuhan tidak dipenuhi plugin bawaan. Di lab: membuka payload terenkripsi sebelum sampai ke backend, sehingga Go tidak perlu diubah.

### Fase eksekusi

| Fase | Waktu | Contoh penggunaan |
|---|---|---|
| `rewrite` | awal request | ubah URI, autentikasi |
| `access` | sebelum ke backend | pembatasan, dekripsi |
| `header_filter` | header respons datang | ubah header |
| `body_filter` | isi respons datang | ubah isi |
| `log` | setelah selesai | pencatatan, metrik |

### Tiga cara membuat logika sendiri

| Cara | Bahasa | Cocok untuk |
|---|---|---|
| `serverless-pre-function` | Lua inline | percobaan cepat |
| Plugin Lua | Lua | produksi, performa terbaik |
| Plugin runner | Go, Java, Python | tim yang tidak memakai Lua |

### Enkripsi payload bukan pengaman

Key ada di kode Vue, jadi bisa dibaca siapa pun lewat browser. Ini hanya **penyamaran**. Pengaman data di perjalanan adalah **HTTPS**.

---

## Tahap 11: gRPC

### REST vs gRPC

| | REST | gRPC |
|---|---|---|
| Protokol | HTTP/1.1 atau HTTP/2 | HTTP/2 |
| Format | JSON (teks) | Protobuf (biner) |
| Kontrak | opsional (OpenAPI) | wajib (`.proto`) |
| Umum dipakai | browser dan API publik | komunikasi antar service |

### Dukungan APISIX (gratis)

| Arah | Didukung | Cara |
|---|---|---|
| gRPC ke gRPC | ya | upstream scheme `grpc` |
| HTTP ke gRPC | ya | `grpc-transcode` |
| gRPC-Web ke gRPC | ya | `grpc-web` |
| gRPC ke HTTP | tidak ada bawaan | service adapter |

### Kenapa transcoding berguna?

Backend boleh memakai gRPC yang efisien, sementara frontend tetap memanggil REST biasa. Gateway yang menerjemahkan.

---

## Cek Pemahaman

Coba jawab dulu sebelum melihat kunci di bawah.

1. Apa bedanya Consumer dengan user?
2. Kenapa preflight tidak ditolak `jwt-auth`?
3. Kapan memakai `traffic-split`, bukan dua node dalam satu upstream?
4. Apakah isi JWT rahasia?
5. Kenapa label `node` tidak cukup untuk membedakan PHP dan Go di lab?
6. Apa bedanya circuit breaker dan health check?
7. Apa bedanya Plugin Config dan Service?
8. Kenapa mengubah upstream tidak butuh restart?

### Kunci jawaban

1. Consumer adalah aplikasi pemanggil yang terdaftar di APISIX. User adalah orang, tersimpan di database.
2. `cors` berjalan lebih dulu (priority lebih tinggi) dan menjawab `OPTIONS`.
3. Saat versinya berbeda dan perlu aturan rilis, misalnya berdasarkan header.
4. Tidak. Hanya tidak bisa diubah tanpa ketahuan.
5. Keduanya berada di IP yang sama, hanya beda port.
6. Breaker memutus akses ke URI. Health check mengeluarkan node yang sakit dari upstream.
7. Plugin Config hanya plugin. Service berisi backend dan plugin.
8. Konfigurasi disimpan di etcd dan diawasi APISIX terus-menerus.
