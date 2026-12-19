# Deploy gratis: Neon + Vercel

Urutannya penting: **database → API → web**. Jangan pernah menaruh password atau secret di file yang di-commit.

## 0. Sebelum mulai

- Commit dan push kedua repo ke branch `dev` (Vercel membaca dari GitHub).
- Buat akun Neon dan Vercel. Render tidak dipakai lagi karena sekarang mewajibkan kartu, juga untuk plan Free.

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

## 2. API (Vercel)

*Add New → Project*, pilih repo `ledgerline-backend`, beri nama `ledgerline-api`. Vercel mengenali server Go dari `cmd/api/main.go`; region Singapura dan jadwal harian dibaca dari `vercel.json`. Isi environment variable untuk **Production**:

```
APP_ENV=production
DB_HOST=<host Neon, tanpa -pooler>
DB_USER=<user Neon>
DB_PASSWORD=<password Neon>
DB_NAME=ledgerline
DB_SSLMODE=verify-full
DB_MAX_CONNS=3
DB_MIN_CONNS=1
DB_MAX_CONN_IDLE_TIME=1m
JWT_SECRET=<acak 1>
TWO_FACTOR_ENCRYPTION_KEY=<acak 2>
CRON_SECRET=<acak 3>
RECURRING_AUTO_INTERVAL=0
HTTP_CLIENT_IP_HEADER=X-Real-Ip
HTTP_ALLOWED_ORIGINS=<alamat web>
SMTP_ENABLED=false
```

Jangan isi `PORT` atau `HTTP_PORT`; Vercel menentukannya sendiri. Ketiga nilai acak harus berbeda dan minimal 32 karakter. Simpan di password manager: mengganti `TWO_FACTOR_ENCRYPTION_KEY` membuat 2FA yang sudah aktif tidak bisa dipakai. (Kalau data lama dipindahkan dan `.env` lama mengosongkannya, isi `ledgerline-2fa:` disambung `JWT_SECRET` lama.)

Di pengaturan project, jadikan `dev` sebagai production branch. Periksa hasilnya di `https://<nama-api>.vercel.app/health/ready`.

Setiap push ke `dev` langsung men-deploy. Kalau ada migrasi baru, jalankan Opsi B **sebelum** push.

## 3. Web (Vercel)

*Add New → Project*, pilih repo `ledgerline-web-ui`, lalu isi environment variable:

```
LEDGERLINE_API_URL=https://<nama-api>.vercel.app/api/v1
```

Di pengaturan project, jadikan `dev` sebagai production branch, lalu deploy. Setelah alamatnya pasti, perbaiki `HTTP_ALLOWED_ORIGINS` di project API, lalu redeploy.

## 3b. Akun admin pertama

Database bersih tidak punya akun, dan setiap pendaftar mendapat role `User` (tanpa menu Users, Roles, dan Audit). Daftar dulu lewat web, lalu jalankan ini di *SQL Editor* Neon dengan email Anda:

```sql
UPDATE users SET role_id = '00000000-0000-0000-0000-000000000001'
WHERE email = 'email-anda@contoh.com';
```

Hasilnya harus `UPDATE 1`. Keluar, lalu masuk lagi.

## 4. Email reset password (opsional)

Selama `SMTP_ENABLED=false`, kode OTP hanya tercetak di log Vercel. Untuk mengirim email, isi `SMTP_ENABLED=true`, `SMTP_PORT`, `SMTP_TLS=mandatory`, `SMTP_HOST`, `SMTP_USERNAME`, `SMTP_PASSWORD`, dan `SMTP_FROM_ADDRESS`.

## Yang perlu diketahui

- Permintaan pertama setelah lama sepi lebih lambat, karena API dan database perlu bangun.
- Pembayaran otomatis dicatat sekali sehari lewat tengah malam WIB oleh cron Vercel (`/api/v1/jobs/recurring`). Yang terlewat dikejar pada jadwal berikutnya.
- Pembatas jumlah request dihitung per instance, jadi lebih longgar daripada satu server.
- Pendaftaran akun terbuka untuk siapa pun yang tahu alamat webnya.
- Alamat IP di log audit adalah milik server Vercel, bukan milik pengguna.
- Backup rutin tetap perlu: jalankan `pg_dump` ke Neon dan simpan hasilnya di luar Neon.
