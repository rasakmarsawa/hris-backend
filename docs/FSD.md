# Functional Specification Document (FSD): Auth Service

## 1. Pendahuluan

### 1.1 Tujuan Dokumen

Dokumen ini menjelaskan spesifikasi fungsional dan teknis tingkat tinggi untuk **Auth Service** (Layanan Autentikasi). Layanan ini bertanggung jawab mengelola identitas pengguna, proses registrasi, verifikasi email, autentikasi, manajemen sesi multi-perangkat menggunakan JSON Web Token (JWT) dengan mekanisme *Access Token* dan *Refresh Token*, serta pemulihan kata sandi (*Forgot Password*).

### 1.2 Ruang Lingkup

Fitur yang dicakup dalam versi ini meliputi:

1. Registrasi Pengguna (*Register*) & Verifikasi Email (OTP 8 Digit)

2. Autentikasi Pengguna (*Login*) & Proteksi *Brute-Force*

3. Pembaruan Token (*Refresh Token Rotation & Reuse Detection*)

4. Logout & Manajemen Sesi Multi-Perangkat (*Logout All Devices*)

5. Lupa Kata Sandi (*Forgot Password* & *Reset Password* dengan OTP 8 Digit)

## 2. Arsitektur Keamanan & Strategi Token

Layanan ini menggunakan standar **JWT (JSON Web Token)** dengan strategi dua token (*Dual-Token Strategy*) untuk menyeimbangkan keamanan dan pengalaman pengguna (*user experience*).

| Jenis Token / OTP | Masa Berlaku (TTL) | Lokasi Penyimpanan / Pengiriman | Fungsi | 
| ----- | ----- | ----- | ----- | 
| **Access Token** | 15 Menit | Memory / In-App State | Digunakan pada header `Authorization: Bearer <token>` untuk mengakses *protected resource*. | 
| **Refresh Token** | 2 Jam | HTTP-Only, Secure, `SameSite=Strict` Cookie (di-set langsung oleh backend) | Digunakan untuk mendapatkan *Access Token* baru tanpa meminta pengguna login ulang. | 
| **Reset Password OTP** | 10 Menit | OTP 8 Digit via Email (sekali pakai) | Kode OTP numerik 8 digit untuk memvalidasi permintaan pengaturan ulang kata sandi. | 
| **Email Verification OTP** | 24 Jam | OTP 8 Digit via Email (sekali pakai) | Kode OTP numerik 8 digit untuk memverifikasi kepemilikan alamat email saat registrasi. | 

### 2.1 Mekanisme Keamanan Utama

* **Hashing Password, Token & OTP:**

  * Kata sandi di-*hash* menggunakan `Argon2id` atau `bcrypt` (minimal *cost factor* 10).

  * *Refresh Token*, *Reset Password OTP*, dan *Email Verification OTP* di-*hash* menggunakan `SHA-256` sebelum disimpan ke database.

* **Pengelolaan Cookie Backend:** *Refresh Token* di-set secara langsung oleh backend ke dalam cookie browser pengguna melalui HTTP Response Header `Set-Cookie` dengan atribut `HttpOnly; Secure; SameSite=Strict; Max-Age=7200` sehingga tidak dapat diakses oleh JavaScript di sisi klien (mencegah serangan XSS).

* **Refresh Token Rotation & Reuse Detection:** Setiap kali *Refresh Token* digunakan, token lama langsung dicabut (*revoke*) dan diganti dengan *Refresh Token* baru. Jika sistem mendeteksi penggunaan kembali *Refresh Token* yang sudah dicabut (indikasi pencurian token), seluruh sesi aktif milik pengguna tersebut pada *token family* terkait akan langsung di-*revoke*.

* **Token Revocation / Blacklist (Access Token):** Saat pengguna melakukan *logout*, ganti kata sandi, atau akun dinonaktifkan, `jti` (*JWT ID*) dari *Access Token* yang masih aktif dapat dimasukkan ke dalam *blacklist* di Redis hingga masa berlakunya (TTL) habis.

* **Rate Limiting & Brute-Force Protection:**

  * `/login`: Maksimal 5 percobaan gagal berturut-turut dalam 15 menit per kombinasi email/IP (akun dikunci sementara selama 15 menit).

  * `/forgot-password`: Maksimal 3 permintaan per jam per email/IP untuk mencegah *email bombing*.

  * `/verify-email` & `/reset-password`: Maksimal 5 percobaan salah per OTP untuk mencegah *brute-force* pada kode 8 digit.

  * `/register`: Pembatasan berbasis IP untuk mencegah pembuatan akun spam.

## 3. Spesifikasi Fungsional

### 3.1 Registrasi Pengguna & Verifikasi Email

Memungkinkan pengguna baru membuat akun dan memvalidasi kepemilikan email menggunakan kode OTP 8 digit sebelum mengakses fitur penuh.

* **Alur Utama Registrasi:**

  1. Pengguna mengirimkan nama lengkap, email, dan kata sandi.

  2. Sistem memvalidasi format input dan memastikan email belum terdaftar.

  3. Sistem melakukan *hashing* pada kata sandi dan menyimpan data pengguna dengan status `PENDING_VERIFICATION` (`is_verified = false`).

  4. Sistem membuat **OTP 8 digit** acak kriptografis (berlaku 24 jam), menyimpan *hash*-nya ke database, dan mengirimkannya ke email pengguna.

  5. Sistem mengembalikan respons sukses beserta data profil dasar (tanpa kata sandi).

* **Alur Verifikasi Email:**

  1. Pengguna memasukkan email dan kode **OTP 8 digit** yang diterima melalui email.

  2. Sistem memvalidasi kecocokan *hash* OTP dan masa berlakunya.

  3. Sistem mengubah status pengguna menjadi `ACTIVE` (`is_verified = true`) dan menandai OTP sebagai telah digunakan (`used_at = NOW()`).

* **Validasi Bisnis Input:**

  * Email harus unik dan sesuai format standar RFC 5322.

  * Kata sandi minimal 8 karakter, wajib mengandung minimal 1 huruf besar, 1 huruf kecil, 1 angka, dan 1 karakter khusus (`!@#$%^&*`, dll.).

  * OTP wajib berupa 8 digit angka (`0-9`).

### 3.2 Autentikasi Pengguna (Login)

Memverifikasi kredensial pengguna dan memberikan sesi aktif berupa JWT.

* **Alur Utama:**

  1. Pengguna mengirimkan email dan kata sandi.

  2. Sistem memeriksa batas *rate limiting* dan status penguncian akun.

  3. Sistem mencari pengguna berdasarkan email dan memvalidasi *hash* kata sandi.

  4. Sistem memastikan status akun adalah `ACTIVE` (sudah terverifikasi dan tidak di-ban).

  5. Jika valid, sistem membuat pasangan *Access Token* (15 menit) dan *Refresh Token* (2 jam).

  6. Sistem menyimpan *hash* dari *Refresh Token*, `jti`, `ip_address`, dan `user_agent` ke tabel `refresh_tokens`.

  7. Sistem memperbarui `last_login_at` pada tabel `users`.

  8. **Backend secara langsung menyematkan *Refresh Token* ke dalam cookie browser pengguna** melalui header `Set-Cookie` (HTTP-Only, Secure, `SameSite=Strict`, `Max-Age=7200`) dan mengembalikan *Access Token* di dalam body JSON.

* **Penanganan Kesalahan:**

  * Gunakan pesan error generik (`"Email atau kata sandi salah"`) untuk mencegah *user enumeration attack*.

### 3.3 Pembaruan Token (Refresh Token)

Memperpanjang sesi pengguna secara transparan dengan menerapkan rotasi token.

* **Alur Utama:**

  1. Client mengirimkan permintaan ke endpoint refresh (Cookie *Refresh Token* otomatis terkirim oleh browser).

  2. Sistem memvalidasi tanda tangan JWT, masa berlaku (2 jam), dan mencocokkan *hash* token di database.

  3. **Reuse Detection:** Jika token sudah berstatus `revoked`, sistem segera mencabut seluruh token aktif milik pengguna tersebut dan mengembalikan `401 Unauthorized`.

  4. Jika valid, sistem mencabut *Refresh Token* lama, menerbitkan pasangan *Access Token* & *Refresh Token* baru (dengan masa berlaku 2 jam baru), menyimpannya ke database dengan `family_id` yang sama, serta meng-update cookie browser secara langsung melalui `Set-Cookie`.

### 3.4 Logout & Manajemen Sesi Multi-Perangkat

Mengakhiri sesi pada perangkat saat ini atau seluruh perangkat yang terhubung.

* **Alur Logout (Perangkat Saat Ini):**

  1. Sistem mencabut *Refresh Token* terkait dari database.

  2. Sistem menambahkan `jti` *Access Token* ke Redis *blacklist* (opsional/sesuai kebutuhan keamanan tinggi).

  3. Backend menghapus cookie *Refresh Token* dari browser pengguna melalui `Set-Cookie` (`Max-Age=0`).

* **Alur Logout Semua Perangkat (`logout-all`):**

  1. Pengguna terautentikasi meminta keluar dari seluruh sesi.

  2. Sistem mencabut (`revoked_at = NOW()`) seluruh baris *Refresh Token* aktif milik `user_id` tersebut.

  3. Backend menghapus cookie pada perangkat saat ini.

### 3.5 Lupa Kata Sandi (Forgot & Reset Password)

Memungkinkan pengguna mengatur ulang kata sandi yang terlupakan melalui kode OTP 8 digit sekali pakai.

* **Alur Permintaan Reset (`forgot-password`):**

  1. Pengguna memasukkan alamat email terdaftar.

  2. Sistem **selalu** mengembalikan respons sukses generik (`"Jika email terdaftar, kode OTP reset kata sandi telah dikirim"`) untuk mencegah *user enumeration attack*.

  3. Jika email ditemukan dan aktif, sistem membuat **OTP 8 digit** acak kriptografis (berlaku **10 menit**), menyimpan *hash*-nya di database, dan mengirimkannya ke email pengguna.

* **Alur Pembaruan Kata Sandi (`reset-password`):**

  1. Pengguna mengirimkan email, kode **OTP 8 digit**, dan kata sandi baru.

  2. Sistem memvalidasi kekuatan kata sandi baru, keberadaan OTP, kecocokan *hash*, dan memastikan belum melewati batas waktu **10 menit**.

  3. Sistem memperbarui *hash* kata sandi pengguna di database.

  4. Sistem menandai OTP sebagai telah digunakan (`used_at = NOW()`).

  5. **Invalidasi Sesi:** Sistem mencabut semua *Refresh Token* aktif milik pengguna tersebut untuk memaksa login ulang di seluruh perangkat.

## 4. Spesifikasi API Endpoint

| Method | Endpoint | Deskripsi | Autentikasi | 
| ----- | ----- | ----- | ----- | 
| `POST` | `/api/v1/auth/register` | Mendaftarkan akun pengguna baru | Publik | 
| `POST` | `/api/v1/auth/verify-email` | Memverifikasi alamat email menggunakan OTP 8 digit | Publik (dengan Email & OTP) | 
| `POST` | `/api/v1/auth/login` | Login dan mendapatkan Access Token serta Set-Cookie Refresh Token | Publik | 
| `POST` | `/api/v1/auth/refresh` | Mendapatkan Access Token baru (dengan rotasi Refresh Token) | Refresh Token Cookie | 
| `POST` | `/api/v1/auth/logout` | Mengakhiri sesi perangkat saat ini | Bearer / Cookie | 
| `POST` | `/api/v1/auth/logout-all` | Mengakhiri seluruh sesi di semua perangkat | Bearer Token | 
| `POST` | `/api/v1/auth/forgot-password` | Meminta kode OTP 8 digit reset kata sandi | Publik | 
| `POST` | `/api/v1/auth/reset-password` | Mengatur ulang kata sandi menggunakan OTP 8 digit | Publik (dengan Email & OTP) | 

### 4.1 Standar Respons Error & Kode Status HTTP

Seluruh respons error menggunakan struktur JSON yang konsisten:

```json
{
  "status": "error",
  "error": {
    "code": "INVALID_CREDENTIALS",
    "message": "Email atau kata sandi salah.",
    "details": []
  }
}
```

| Kode HTTP | Arti / Penggunaan | Contoh `code` | 
| ----- | ----- | ----- | 
| `400 Bad Request` | Validasi input gagal (password lemah, format email/OTP salah) | `VALIDATION_ERROR`, `INVALID_OTP` | 
| `401 Unauthorized` | Token/OTP tidak valid, kedaluwarsa, atau kredensial salah | `INVALID_CREDENTIALS`, `TOKEN_EXPIRED`, `OTP_EXPIRED`, `TOKEN_REUSED` | 
| `403 Forbidden` | Akun belum terverifikasi atau dinonaktifkan (banned) | `EMAIL_NOT_VERIFIED`, `ACCOUNT_SUSPENDED` | 
| `409 Conflict` | Email sudah terdaftar saat registrasi | `EMAIL_ALREADY_EXISTS` | 
| `429 Too Many Requests` | Melebihi batas *rate limit* | `RATE_LIMIT_EXCEEDED` | 

### 4.2 Contoh Payload & Respons Utama

#### Login Request (`POST /api/v1/auth/login`)

```json
{
  "email": "user@example.com",
  "password": "PasswordKuat123!"
}
```

#### Login Response (`200 OK`)

```json
{
  "status": "success",
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIsIn...",
    "token_type": "Bearer",
    "expires_in": 900,
    "user": {
      "id": "uuid-v4-string",
      "name": "Budi Santoso",
      "email": "user@example.com",
      "role": "user",
      "is_verified": true
    }
  }
}
```

*(Catatan: `refresh_token` di-set langsung oleh backend ke browser melalui HTTP Response Header `Set-Cookie: refresh_token=...; HttpOnly; Secure; SameSite=Strict; Max-Age=7200; Path=/api/v1/auth/refresh`)*

## 5. Rancangan Skema Database

### Tabel: `users`

| Kolom | Tipe Data | Keterangan | 
| ----- | ----- | ----- | 
| `id` | `UUID` | Primary Key | 
| `name` | `VARCHAR(100)` | Nama lengkap pengguna | 
| `email` | `VARCHAR(255)` | Unique, Not Null | 
| `password_hash` | `VARCHAR(255)` | Hasil hashing Argon2id/bcrypt | 
| `role` | `VARCHAR(50)` | Default: `'user'` | 
| `status` | `VARCHAR(30)` | `PENDING_VERIFICATION`, `ACTIVE`, `SUSPENDED` | 
| `is_verified` | `BOOLEAN` | Default: `false` | 
| `last_login_at` | `TIMESTAMP` | Nullable; waktu login sukses terakhir | 
| `created_at` | `TIMESTAMP` | Waktu pembuatan | 
| `updated_at` | `TIMESTAMP` | Waktu pembaruan terakhir | 

### Tabel: `refresh_tokens`

| Kolom | Tipe Data | Keterangan | 
| ----- | ----- | ----- | 
| `id` | `UUID` | Primary Key (`jti`) | 
| `user_id` | `UUID` | Foreign Key ke `users.id` | 
| `family_id` | `UUID` | Pengelompokan sesi untuk *reuse detection* | 
| `token_hash` | `VARCHAR(255)` | SHA-256 hash dari refresh token | 
| `ip_address` | `VARCHAR(45)` | Alamat IP perangkat (IPv4/IPv6) | 
| `user_agent` | `TEXT` | Informasi browser/perangkat | 
| `expires_at` | `TIMESTAMP` | Berlaku 2 jam sejak diterbitkan | 
| `revoked_at` | `TIMESTAMP` | Nullable; terisi jika token dicabut | 
| `created_at` | `TIMESTAMP` | Waktu penerbitan | 

### Tabel: `password_resets`

| Kolom | Tipe Data | Keterangan | 
| ----- | ----- | ----- | 
| `id` | `UUID` | Primary Key | 
| `user_id` | `UUID` | Foreign Key ke `users.id` | 
| `otp_hash` | `VARCHAR(255)` | SHA-256 hash dari OTP 8 digit | 
| `expires_at` | `TIMESTAMP` | Berlaku 10 menit | 
| `used_at` | `TIMESTAMP` | Nullable; mencegah penggunaan ulang | 
| `created_at` | `TIMESTAMP` | Waktu permintaan | 

### Tabel: `email_verifications`

| Kolom | Tipe Data | Keterangan | 
| ----- | ----- | ----- | 
| `id` | `UUID` | Primary Key | 
| `user_id` | `UUID` | Foreign Key ke `users.id` | 
| `otp_hash` | `VARCHAR(255)` | SHA-256 hash dari OTP 8 digit | 
| `expires_at` | `TIMESTAMP` | Berlaku 24 jam | 
| `used_at` | `TIMESTAMP` | Nullable; mencegah penggunaan ulang | 
| `created_at` | `TIMESTAMP` | Waktu permintaan | 

### Tabel: `audit_logs`

| Kolom | Tipe Data | Keterangan | 
| ----- | ----- | ----- | 
| `id` | `UUID` | Primary Key | 
| `user_id` | `UUID` | Nullable; Foreign Key ke `users.id` | 
| `event` | `VARCHAR(100)` | Contoh: `LOGIN_SUCCESS`, `LOGIN_FAILED`, `PASSWORD_RESET` | 
| `ip_address` | `VARCHAR(45)` | Alamat IP pengakses | 
| `user_agent` | `TEXT` | Informasi perangkat | 
| `metadata` | `JSONB` | Data tambahan terkait event | 
| `created_at` | `TIMESTAMP` | Waktu kejadian | 

## 6. Persyaratan Non-Fungsional (NFR)

1. **Performa:** Waktu respons endpoint verifikasi/refresh token di bawah **200ms (p95)** dan login di bawah **300ms (p95)** (memperhitungkan beban komputasi hashing).

2. **Skalabilitas & Ketersediaan:** Layanan dirancang *stateless* untuk validasi *Access Token* agar mudah di-*scale* secara horizontal; mendukung target minimal 1.000 *concurrent users*.

3. **Audit Logging:** Seluruh aktivitas sensitif (login sukses/gagal, perubahan kata sandi, pencabutan token, deteksi *token reuse*, gagal OTP) wajib dicatat di `audit_logs`.

4. **Kepatuhan Keamanan:** Seluruh komunikasi API wajib menggunakan HTTPS (TLS 1.2+) pada lingkungan *staging* dan *production*.