# Deploy gratis: Neon + Render + Vercel

Urutannya penting: **database → API → web**. Jangan pernah menaruh password atau secret di file yang di-commit.

## 0. Sebelum mulai

- Commit dan push kedua repo ke branch `dev` (Render dan Vercel membaca dari GitHub).
- Buat akun Neon, Render, dan Vercel.

## 1. Database (Neon)

Buat project **PostgreSQL 17** di region **Singapore**. Dari menu *Connect*, matikan *Connection pooling*, lalu catat host, user, password, dan nama database.

Jalankan di PowerShell, dari folder `ledgerline-backend`, dengan Docker Desktop menyala:

```powershell
$env:PGHOST = "ep-xxxx.ap-southeast-1.aws.neon.tech"
$env:PGUSER = "..."
$env:PGPASSWORD = "..."
$env:PGDATABASE = "..."
```

**Keputusan: mulai dari database bersih, jadi langsung ke Opsi B.** Opsi A hanya kalau nanti berubah pikiran.

### Opsi A: pindahkan data yang sekarang

Database Neon harus masih kosong. Sesuaikan `postgres` dan `ledgerline` kalau `DB_USER` / `DB_NAME` di `.env` berbeda.

```powershell
docker exec ledgerline-postgres pg_dump -U postgres -Fc -f /tmp/move.dump ledgerline
docker cp ledgerline-postgres:/tmp/move.dump ../backups/move-to-neon.dump
docker run --rm -v "${PWD}/../backups:/b" -e PGHOST -e PGUSER -e PGPASSWORD -e PGDATABASE -e PGSSLMODE=require postgres:17-alpine sh -c 'pg_restore --no-owner --no-acl --exit-on-error -d "$PGDATABASE" /b/move-to-neon.dump'
```

Lanjutkan dengan Opsi B untuk menjalankan migrasi yang belum ada di data lama.

### Opsi B: mulai kosong, atau perbarui skema

Ulangi perintah ini setiap ada migrasi baru, **sebelum** deploy API:

```powershell
docker run --rm -v "${PWD}/db/migrations:/migrations" migrate/migrate:v4.18.1 -path /migrations -database "postgres://$($env:PGUSER):$($env:PGPASSWORD)@$($env:PGHOST):5432/$($env:PGDATABASE)?sslmode=require" up
```

## 2. API (Render)

*New → Blueprint*, pilih repo `ledgerline-backend`, branch `dev`. Render membaca `render.yaml` dan meminta nilai berikut:

| Variable | Isi |
|---|---|
| `DB_HOST`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` | dari Neon |
| `HTTP_ALLOWED_ORIGINS` | alamat web, misalnya `https://ledgerline-xxx.vercel.app` (boleh tebakan dulu, lalu diperbaiki) |
| `TWO_FACTOR_ENCRYPTION_KEY` | lihat di bawah |

`JWT_SECRET` dibuat otomatis oleh Render.

**`TWO_FACTOR_ENCRYPTION_KEY`:**
- Data lama dipindahkan dan `.env` lama mengosongkan variable ini: isi `ledgerline-2fa:` disambung `JWT_SECRET` lama, tanpa spasi. Nilai lain membuat 2FA yang sudah aktif tidak bisa dipakai.
- Mulai kosong: isi nilai acak minimal 32 karakter.

Simpan nilainya di password manager. Periksa hasilnya di `https://<nama>.onrender.com/health/ready`.

Deploy otomatis dimatikan. Untuk versi baru: jalankan migrasi (Opsi B), lalu *Manual Deploy*.

## 3. Web (Vercel)

*Add New → Project*, pilih repo `ledgerline-web-ui`, lalu isi environment variable:

```
LEDGERLINE_API_URL=https://<nama>.onrender.com/api/v1
```

Di pengaturan project, jadikan `dev` sebagai production branch, lalu deploy. Setelah alamatnya pasti, perbaiki `HTTP_ALLOWED_ORIGINS` di Render.

## 3b. Akun admin pertama

Database bersih tidak punya akun, dan setiap pendaftar mendapat role `User` (tanpa menu Users, Roles, dan Audit). Daftar dulu lewat web, lalu jalankan ini di *SQL Editor* Neon dengan email Anda:

```sql
UPDATE users SET role_id = '00000000-0000-0000-0000-000000000001'
WHERE email = 'email-anda@contoh.com';
```

Hasilnya harus `UPDATE 1`. Keluar, lalu masuk lagi.

## 4. Email reset password (opsional)

Selama `SMTP_ENABLED=false`, kode OTP hanya tercetak di log Render. Untuk mengirim email, pakai penyedia yang mendukung port **2525** (Render gratis memblokir 25, 465, 587), lalu isi `SMTP_ENABLED=true`, `SMTP_HOST`, `SMTP_USERNAME`, `SMTP_PASSWORD`, dan `SMTP_FROM_ADDRESS`.

## Yang perlu diketahui

- API tidur setelah 15 menit tanpa akses, lalu butuh sekitar 1 menit untuk bangun.
- Pembayaran otomatis diproses saat API bangun, lalu tiap jam selama menyala.
- Pendaftaran akun terbuka untuk siapa pun yang tahu alamat webnya.
- Alamat IP di log audit adalah milik server Vercel, bukan milik pengguna.
- Backup rutin tetap perlu: jalankan `pg_dump` ke Neon dan simpan hasilnya di luar Neon.
