---
id: w1-03-postgresql-pgx
phase: go-backend
week: 1
title: "PostgreSQL กับ pgx: เปลี่ยน MemoryRepository เป็นฐานข้อมูลจริงโดยไม่แตะ Service"
tier: must
estimated_hours: 4
prerequisites: [w1-01-go-fundamentals, w1-02-context-and-http]
capstone_milestone: M1
outcome: "PostgresRepository ที่ผ่าน contract test ชุดเดียวกับ MemoryRepository, migration ที่รันซ้ำได้, และ go run ./cmd/api -store postgres ให้ผลเหมือนบทที่ 2 แต่ข้อมูลอยู่รอดหลังรีสตาร์ท"
tested_with: "SQL ทั้งหมด: PostgreSQL 16.15 · โค้ด Go ที่ไม่พึ่ง pgx: go1.24.7 · โค้ดที่ import pgx: ยังไม่เคยคอมไพล์กับ pgx จริง (ดูกล่องสถานะ)"
last_verified: 2026-12-04
---

# บทที่ 3 — PostgreSQL กับ `pgx`

บทที่ 1 วาง `Repository` interface ไว้ บทที่ 2 ต่อ HTTP เข้ากับ Service บทนี้คือตอนที่ข้อตกลงนั้นให้ผล: **เปลี่ยนที่เก็บข้อมูลจากหน่วยความจำเป็น PostgreSQL โดยไม่แก้ `Service` และ handler สักบรรทัด** ที่ไฟล์เดียวที่รู้ว่ามีฐานข้อมูลคือ `main.go`

## ⚠️ สถานะการทดสอบ — อ่านก่อนเริ่ม

บทนี้ผมเขียนในสภาพแวดล้อมที่ **ดาวน์โหลด Go module ภายนอกไม่ได้** จึงไม่เคยคอมไพล์โค้ดกับ `pgx` ตัวจริง นี่คือสิ่งที่ตรวจจริงและสิ่งที่ยังไม่ได้ตรวจ:

| ส่วน | สถานะ | หลักฐาน |
|---|---|---|
| `migrations/0001`, `scripts/migrate.sh`, `scripts/seed.sql` | ✅ รันจริง | PostgreSQL 16.15 ด้วยผู้ใช้ที่ **ไม่ใช่** superuser รันซ้ำแล้วไม่ทำอะไรซ้ำ |
| SQL ทั้ง 4 statement ในไฟล์ `repository.go` | ✅ รันจริง | ดึงค่าคงที่ออกจากซอร์ส Go แล้วรันกับ Postgres ครบ 13 กรณีของ contract + Get ผ่านทั้งหมด |
| `containsPattern` (escape wildcard) | ✅ `go test` ผ่าน | 7 กรณี |
| `MemoryRepository` ผ่าน contract suite | ✅ `go test -race` ผ่าน | 14 subtests |
| บทที่ 1–2 (catalog, httpapi) | ✅ `go test -race` ผ่านหลังแก้ไฟล์ในบทนี้ | |
| โค้ดที่ import `pgx` (`repository.go`, `main.go`) | ⚠️ คอมไพล์ผ่านกับ **stub ที่ผมเขียนเอง** | จับข้อผิดพลาดในโค้ดผมได้ แต่ไม่ได้พิสูจน์ว่า signature ของ pgx จริงตรงกัน |
| `repository_test.go` (integration กับ Postgres จริง) | ⚠️ **ยังไม่เคยรัน** | ต้องมี pgx จริง: ตรวจแล้วว่า "ข้าม" ได้ถูกต้องเมื่อไม่ตั้ง `TEST_DATABASE_URL` |
| `docker-compose.yml` | ⚠️ ตรวจ syntax (`docker compose config`) แต่ไม่ได้ start container | ไม่มี Docker daemon ในที่ที่ผมทำงาน |
| ผลลัพธ์ในหัวข้อ 6 (`curl` กับ `-store postgres`) | ⚠️ ยังไม่ได้จับจริง | เป็น "ผลที่ควรได้" จากตรรกะ ไม่ใช่ output ที่รันมา |

**ส่วนของ pgx ที่ยืนยันกับเอกสารทางการแล้ว (4 ธ.ค. 2026):** มี `pgx.ErrNoRows`, `pgx.CollectRows`, `pgx.RowToStructByName`, `pgx.BeginFunc`
**ส่วนที่ผมเขียนจากความจำและยังไม่ได้ยืนยัน:** `pgxpool.New`, `(*Pool).Ping/Query/QueryRow/Exec/Close`, และเมธอดของ `pgx.Rows` (`Next`, `Scan`, `Err`, `Close`)

**ถ้าคอมไพล์ไม่ผ่านหรือ test ไม่ผ่านบนเครื่องคุณ ให้ส่งข้อความ error มาให้ผม** ถือเป็นขั้นตอนปกติของบทนี้ ไม่ใช่ความล้มเหลวของคุณ ในหัวข้อ 5.7 มี checklist สำหรับยืนยันบทนี้บนเครื่องคุณ และเมื่อผ่านแล้วผมจะเปลี่ยนสถานะเป็น ✅ ใน PROJECT_STATE

## 1. Learning Objectives

เมื่อจบบทนี้ คุณจะ:

1. ออกแบบตารางและ constraint ใน PostgreSQL และอธิบายได้ว่าทำไม constraint ใน DB จึงเป็น "ตาข่ายนิรภัย" ไม่ใช่ที่แทนที่ validation ใน Service
2. เขียน migration แบบ forward-only ที่รันซ้ำได้ และอธิบายได้ว่า transactional DDL ให้อะไร
3. เขียน `Repository` ด้วย `pgx` โดยใช้ SQL แบบ parameterized และปิดทุก resource (`rows.Close`, `rows.Err`)
4. แปลง error ของ driver เป็น error ของ domain (`pgx.ErrNoRows` → `catalog.ErrNotFound`) และรักษา `context` ให้ทำงานทะลุถึงฐานข้อมูล
5. ใช้ **contract test** ให้ implementation สองตัวพิสูจน์ว่าแทนกันได้จริง
6. อธิบายได้ว่าทำไม `LIKE` ต้อง escape และทำไมผล "เหมือนกัน" ต้องพิสูจน์กับฐานข้อมูลจริง

## 2. Prerequisites

- จบบทที่ 1–2 และ `go test -race ./...` ผ่านก่อนเริ่ม
- **Docker** (สำหรับ PostgreSQL) หรือ PostgreSQL 16+ ที่ติดตั้งเอง และ **`psql`** บนเครื่อง (ตัวรัน migration ใช้ `psql`)
- `bash` สำหรับ `scripts/migrate.sh` (Windows: ใช้ WSL หรือ Git Bash)
- เครือข่ายสำหรับ `go get`
- **เวอร์ชัน Go:** pgx รุ่นปัจจุบันระบุว่าต้องใช้ **Go 1.25 ขึ้นไป** (README ที่เปิดอ่านเมื่อ 4 ธ.ค. 2026) `go get` จะยก `go` ใน `go.mod` ขึ้นให้เอง และถ้าเครื่องคุณเก่ากว่า Go 1.21+ จะดาวน์โหลด toolchain ที่ต้องการให้ตามค่าเริ่มต้นของ `GOTOOLCHAIN` ตรวจด้วย `go version` หลัง `go get`

> **หลังบทนี้โปรเจกต์ไม่ใช่ "standard library อย่างเดียว" อีกต่อไป** ต้อง `go get` ก่อน `go build ./cmd/api` ได้ (บทที่ 1–2 ไม่ต้อง)

## 3. ORM ที่คุณรู้จัก vs SQL ตรง ๆ ใน Go

| เรื่อง | Django ORM / Rails ActiveRecord / EF Core | **Go + pgx (บทนี้)** |
|---|---|---|
| เขียน query | เมธอดของ model (`Product.objects.filter(...)`) | **SQL เป็นค่าคงที่ string** พร้อม `$1, $2` |
| แปลงแถว → object | อัตโนมัติ | **เขียน `Scan` เอง** ทุกคอลัมน์ |
| Migration | สร้างจาก model ให้ (`makemigrations`, EF migrations) | **เขียน SQL เอง** ไม่มีการสร้างอัตโนมัติ |
| Connection | framework จัดการ | **`pgxpool` ในโปรเซสเรา** กำหนดขนาดเอง |
| `NULL` | `None` / `nil` | ไม่มี `null` ใน Go: เราใช้ `NOT NULL` ทุกคอลัมน์เพื่อไม่ต้องเจอปัญหานี้ |
| ผลของความผิดพลาด | ORM ซ่อน SQL ที่แย่ (N+1) | **เห็นทุก query** แต่ต้องรับผิดชอบเอง |

**ทำไมบทนี้เลือก SQL ตรง ๆ ไม่ใช้ ORM:** Capstone ต้องให้ Agent ภายนอกเรียกได้ในปริมาณมาก query ที่คาดเดาได้และเห็นได้ครบคือสิ่งที่ต้องการ และผู้สัมภาษณ์สาย Go มักถามว่า "ทำ transaction/escape/pool เองเป็นหรือไม่"

> **การเปลี่ยนแปลงจาก Roadmap (ขออนุมัติ):** Roadmap ตั้งค่าเริ่มต้นเป็น "sqlc + pgx" บทนี้ใช้ **pgx ตรง ๆ** ก่อน เหตุผล: (1) ข้อความใน Roadmap ก็ระบุว่า "pgx/sqlc (เลือก 1)" (2) sqlc คือตัวสร้างโค้ดจากไฟล์ SQL ซึ่งผมรันที่นี่ไม่ได้ จึงตรวจโค้ดที่มันสร้างไม่ได้ (3) การเขียน `Scan` เองหนึ่งครั้งทำให้เข้าใจว่า sqlc ประหยัดอะไร ค่าคงที่ SQL ในบทนี้ย้ายไปไฟล์ `.sql` ของ sqlc ได้แทบตรง ๆ ในภายหลัง ถ้าคุณอยากใช้ sqlc ตั้งแต่ตอนนี้ บอกได้

## 4. ภาพรวม: อะไรเปลี่ยน อะไรไม่เปลี่ยน

```mermaid
flowchart LR
  H[httpapi handlers<br/>ไม่แก้] --> SVC[catalog.Service<br/>ไม่แก้]
  SVC --> REPO{{catalog.Repository<br/>interface}}
  MEM[MemoryRepository<br/>เติมแค่ ctx.Err ในบทที่ 2] -.ผ่าน.-> C[repotest.Run<br/>contract suite]
  PG[postgres.Repository<br/>ใหม่] -.ผ่าน.-> C
  REPO --- MEM
  REPO --- PG
  PG --> POOL[(pgxpool)] --> DB[(PostgreSQL)]
  MAIN[main.go<br/>-store flag] -->|เลือก| REPO
```

```
marketplace/api/
├── docker-compose.yml               ← PostgreSQL สำหรับพัฒนา (ใหม่)
├── migrations/0001_create_products.sql
├── scripts/
│   ├── migrate.sh                   ← ตัวรัน migration อย่างง่าย
│   ├── seed.sql                     ← ข้อมูลตัวอย่าง (ไม่ใช่ migration)
│   └── init-test-db.sql             ← สร้าง marketplace_test
├── cmd/api/main.go                  ← แก้: flag -store
└── internal/
    ├── catalog/
    │   ├── repotest/repotest.go     ← contract suite (ใหม่)
    │   └── memory_contract_test.go  ← รัน suite กับ Memory (ใหม่)
    └── postgres/
        ├── repository.go            ← ใหม่
        ├── like.go (+ test)         ← escape wildcard
        └── repository_test.go       ← integration (ข้ามถ้าไม่มี DB)
```

## 5. ทีละขั้น

### 5.1 เริ่ม PostgreSQL

```bash
cd marketplace/api
docker compose up -d db
docker compose ps                    # รอจนสถานะเป็น healthy
```

`docker-compose.yml` ใช้ image `postgres:16`, เปิดพอร์ตที่ `127.0.0.1` เท่านั้น (เครื่องอื่นในเครือข่ายเข้าไม่ได้), และสร้างฐานข้อมูลที่สองชื่อ `marketplace_test` ตอนสร้างครั้งแรก

**ทำไม PostgreSQL 16 ทั้งที่มีรุ่นใหม่กว่า:** ตรวจที่ postgresql.org/support/versioning เมื่อ 4 ธ.ค. 2026: PostgreSQL **19 ออกเมื่อ 19 พ.ย. 2026** (ใหม่ 2 สัปดาห์), 18 (18.7) อยู่ในรุ่นที่ได้รับการซัพพอร์ต, **16 ซัพพอร์ตถึง 9 พ.ย. 2028** SQL ในบทนี้ทดสอบกับ 16.15 และใช้แต่ความสามารถเก่า (CHECK, GIN, `ON CONFLICT`, `pg_trgm`) การอัปเกรดภายหลังทำได้ แต่ **ต้องอ่าน release notes ของ image ก่อน** (บางรุ่นเปลี่ยนตำแหน่ง data directory ที่ volume ต้อง mount ผมไม่ได้ตรวจเรื่องนี้)

Connection string (DSN) ของเรา:

```bash
export DATABASE_URL='postgres://marketplace:dev@127.0.0.1:5432/marketplace?sslmode=disable'
```

- ถ้ารหัสผ่านมีอักขระพิเศษ ต้อง **percent-encode** (`@` → `%40`) pgx v5.11 เปลี่ยนมาตาม parser ของ libpq: `+` เป็นตัวอักษรจริง และ percent-encoding ที่ผิดรูปจะเป็น error (จาก release notes ที่เปิดอ่านเมื่อ 4 ธ.ค. 2026)
- `sslmode=disable` เฉพาะเครื่องพัฒนา; production ใช้ TLS
- **DSN คือความลับ** มีรหัสผ่านอยู่ข้างใน ห้าม log (ดูหัวข้อ 8)

### 5.2 Schema และ Migration

`migrations/0001_create_products.sql` (ตัดคอมเมนต์):

```sql
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE products (
    id           TEXT        PRIMARY KEY,
    name         TEXT        NOT NULL,
    description  TEXT        NOT NULL DEFAULT '',
    price_satang BIGINT      NOT NULL,
    stock        INTEGER     NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT products_id_not_empty       CHECK (id <> ''),
    CONSTRAINT products_name_not_blank     CHECK (btrim(name) <> ''),
    CONSTRAINT products_price_positive     CHECK (price_satang > 0),
    CONSTRAINT products_stock_not_negative CHECK (stock >= 0)
);

CREATE INDEX products_name_trgm_idx        ON products USING gin (name        gin_trgm_ops);
CREATE INDEX products_description_trgm_idx ON products USING gin (description gin_trgm_ops);
```

**การตัดสินใจในตาราง:**

| เลือก | เหตุผล |
|---|---|
| `price_satang BIGINT` | ตรงกับ `Money int64` ของบทที่ 1 และชื่อบอกหน่วย ไม่ใช้ `NUMERIC`/`FLOAT` |
| `TEXT` ไม่ใช่ `VARCHAR(n)` | ใน PostgreSQL ไม่มีข้อดีด้านประสิทธิภาพของ `VARCHAR(n)`; ถ้าต้องจำกัดความยาวใช้ `CHECK (length(...) <= n)` (ยังไม่ใส่ เพราะ domain ยังไม่มีกฎความยาว ต้องเพิ่มพร้อมกันทั้งสองที่ ไม่งั้น DB จะปฏิเสธสิ่งที่ Service ยอมรับ) |
| `TIMESTAMPTZ` | เก็บเป็นเวลาสัมบูรณ์ แสดงตามโซนเวลาของ client ไม่ใช้ `TIMESTAMP` ที่ไม่มีโซน |
| `NOT NULL` ทุกคอลัมน์ | Go ไม่มี `null` การจัดการ NULL ทุกจุดคือภาระที่เราเลี่ยงได้ |
| ตั้งชื่อ constraint เอง | ข้อความ error จะระบุชื่อ (`products_price_positive`) อ่านออกทันที |
| CHECK ซ้ำกับ `Product.Validate()` | **ตาข่ายนิรภัย:** Service ให้ข้อความที่ดีและมาก่อน; constraint กันกรณีที่ bug, สคริปต์ import หรือบริการอื่นข้าม Service ไป การไปชน constraint ใน production = มี bug → ตอบ HTTP 500 และ log |
| `pg_trgm` + GIN | ทำให้ `ILIKE '%ข้อความ%'` ไม่ต้องไล่ทุกแถว (หัวข้อ 5.3) |

**กฎของ migration ในโปรเจกต์นี้ (อยู่ในหัวไฟล์ด้วย):**

1. **Forward-only:** ห้ามแก้ migration ที่ถูก apply ไปแล้ว **ที่ไหนก็ตาม** (รวมเครื่องเพื่อนร่วมทีม) แก้ด้วย migration ใหม่
2. **1 migration = 1 transaction** PostgreSQL รองรับ DDL ใน transaction: ถ้าล้มกลางทาง ไม่เหลืออะไรค้าง (MySQL ทำไม่ได้)
3. ตั้งชื่อ `NNNN_คำอธิบาย.sql` เรียงตามตัวเลข

**ตัวรัน `scripts/migrate.sh`** ทำงาน 3 อย่าง: สร้างตาราง `schema_migrations`, ข้ามเวอร์ชันที่เคยรัน, และรัน (migration + บันทึกเวอร์ชัน) ใน **transaction เดียว** ผลที่รันจริง:

```
$ scripts/migrate.sh
applying 0001_create_products
done: 1 migration(s) applied
$ scripts/migrate.sh                    # รันซ้ำ
done: 0 migration(s) applied
```

> ตัวรันนี้ตั้งใจให้เล็กพอจะอ่านจบ ก่อน production (W8) พิจารณา golang-migrate หรือ goose ที่มี locking กันรันพร้อมกันและรองรับ down-migration **ข้อจำกัดที่ทดสอบแล้ว:** migration ที่มี `CREATE INDEX CONCURRENTLY` จะล้มด้วย `ERROR: CREATE INDEX CONCURRENTLY cannot run inside a transaction block` (exit code 3) เพราะตัวรันครอบทุกไฟล์ด้วย `BEGIN/COMMIT`

ผู้ใช้ที่ไม่ใช่ superuser สร้าง `pg_trgm` ได้ เพราะเป็น *trusted extension* (PostgreSQL 13+) เจ้าของฐานข้อมูลสร้างเองได้ ผมทดสอบด้วยบทบาท `marketplace` ที่ไม่ใช่ superuser แล้ว (ในคอนเทนเนอร์ของ docker-compose `marketplace` เป็น superuser เพราะ image ตั้งให้ แต่ migration ไม่ต้องการสิทธิ์นั้น)

รันกับฐานข้อมูลทั้งสองและใส่ข้อมูลตัวอย่าง:

```bash
scripts/migrate.sh
psql "$DATABASE_URL" -f scripts/seed.sql          # seed รันซ้ำได้ (ON CONFLICT DO NOTHING)

TEST_DATABASE_URL='postgres://marketplace:dev@127.0.0.1:5432/marketplace_test?sslmode=disable'
DATABASE_URL="$TEST_DATABASE_URL" scripts/migrate.sh
export TEST_DATABASE_URL
```

**พิสูจน์ว่า constraint ทำงาน** (ผลจริง, ตัดบรรทัดยาว):

```
INSERT ... VALUES ('c2', 'x', 0, 1)
ERROR:  new row for relation "products" violates check constraint "products_price_positive"
DETAIL:  Failing row contains (c2, x, , 0, 1, 2026-12-04 16:25:53.445066+07, ...).
```

> ⚠️ สังเกตบรรทัด `DETAIL`: **PostgreSQL ใส่ค่าของทั้งแถวไว้ในข้อความ error** ถ้าแถวมีข้อมูลส่วนตัว (ชื่อ อีเมล ที่อยู่) ข้อมูลนั้นจะอยู่ใน error ที่โค้ดเราได้รับ ด้วยเหตุนี้ `httpapi.writeError` จึงไม่ส่งข้อความของ error ที่ไม่รู้จักให้ client เด็ดขาด (บทที่ 2) และเมื่อ log ต้องรู้ว่า log เก็บข้อมูลเหล่านั้นได้

### 5.3 ค้นหาด้วย SQL

**เป้าหมาย:** ผลต้อง **เหมือน `MemoryRepository` ทุกกรณี** คือ "ชื่อหรือคำอธิบายมีข้อความนี้อยู่ ไม่สนตัวพิมพ์ ตัดช่องว่างหัวท้าย เรียงตาม id"

```go
searchSQL = `SELECT id, name, description, price_satang, stock FROM products
	WHERE name ILIKE $1 ESCAPE '\' OR description ILIKE $1 ESCAPE '\'
	ORDER BY id`
```

**1) ต้อง escape อักขระพิเศษของ `LIKE`** ใน pattern ของ `LIKE`/`ILIKE` อักขระ `%` แปลว่า "อะไรก็ได้" และ `_` แปลว่า "ตัวอักษรใดก็ได้ 1 ตัว" ผู้ใช้ที่พิมพ์ `%` ลงช่องค้นหาไม่ได้ตั้งใจหมายถึง wildcard ผลจริง (ไม่ escape):

```
-- ผู้ใช้ค้นหา "%"  →  pattern '%%%'
p1,p2,p3,p4,p5        ← ได้ทุกแถว ทั้งที่ควรได้เฉพาะ "100% Cotton Tee"
```

`like.go` แก้ที่จุดเดียว:

```go
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func containsPattern(text string) string {
	return "%" + likeEscaper.Replace(text) + "%"
}
```

> นี่ **ไม่ใช่ SQL injection** (ค่าถูกส่งเป็นพารามิเตอร์แยกจากตัว SQL เสมอ) แต่เป็นความต่างของพฤติกรรม และเป็นช่องให้ผู้เรียกสั่ง query ที่ไล่ทุกแถวได้ง่าย ๆ

**2) ทำไมไม่ใช้ Full-text search ตามที่ Roadmap เสนอไว้:** full-text search ทำงานแบบ "คำ" (word-based, มี stemming) จึงให้ผลไม่เหมือน "ข้อความนี้อยู่ในชื่อหรือคำอธิบาย" ที่ `MemoryRepository` ให้ และ contract test ในหัวข้อ 5.5 ตรวจเรื่องนี้ นอกจากนี้ภาษาไทยไม่มีช่องว่างคั่นคำ ซึ่งผมคาดว่าทำให้การแบ่งคำแบบ full-text ใช้ไม่ได้ผลดี **แต่ผมไม่ได้ทดสอบเรื่องนี้ในบทนี้** ถ้าต้องการจัดอันดับความเกี่ยวข้อง (relevance) ในอนาคต ให้ทดสอบกับข้อมูลภาษาไทยจริงก่อนตัดสินใจ

**3) Index แบบ trigram:**

```
-- ปิด seqscan เพื่อพิสูจน์ว่า "ใช้ index ได้" บนตาราง 5 แถว:
Bitmap Heap Scan on products
  Recheck Cond: ((name ~~* '%head%') OR (description ~~* '%head%'))
  ->  BitmapOr
        ->  Bitmap Index Scan on products_name_trgm_idx
        ->  Bitmap Index Scan on products_description_trgm_idx

-- ตั้งค่าปกติ ตาราง 5 แถว:
Seq Scan on products
```

อ่านผลนี้ให้ถูก: ตาราง 5 แถว planner เลือก `Seq Scan` ซึ่ง **ถูกต้อง** (ไล่ 5 แถวถูกกว่าเปิด index) บรรทัดบนพิสูจน์แค่ว่า "ถ้าตารางใหญ่ planner **สามารถ**ใช้ index ทั้งสองตัวรวมกัน (`BitmapOr`)" ไม่ได้พิสูจน์ว่าเร็วขึ้นเท่าไร การวัดประสิทธิภาพต้องใช้ข้อมูลปริมาณจริง ซึ่งผมไม่ได้ทำในบทนี้ ตามเอกสารของ `pg_trgm` pattern ที่สั้นมาก (น้อยกว่า 3 ตัวอักษร) ใช้ index ช่วยไม่ได้ (ไม่ได้ทดสอบเอง)

**4) ⚠️ "ILIKE เหมือน `strings.ToLower`" ไม่จริงเสมอไป** ผลจริงเมื่อเทียบตัว `É` กับ `é` ในฐานข้อมูลที่ตั้ง locale `C`:

```
SELECT 'É' ILIKE 'é',  lower('É') = 'é',  'ABC' ILIKE 'abc'
 f | f | t        ← อักษรนอก ASCII ไม่ถูกแปลงตัวพิมพ์ แต่ ASCII ถูก
```

ใน Go `strings.ToLower("É")` ได้ `é` ดังนั้นถ้าฐานข้อมูลของคุณใช้ locale แบบนี้ `MemoryRepository` กับ `PostgresRepository` จะให้ผลต่างกันสำหรับตัวอักษรเช่น `É` (ในคลัสเตอร์ทดสอบของผมที่ตั้ง `C.UTF-8` ได้ `true`) นี่คือเหตุผลที่ contract test จำกัดเฉพาะ ASCII และภาษาไทย (ไม่มีตัวพิมพ์ใหญ่-เล็ก) และเหตุผลที่ผล "เหมือนกัน" ต้องพิสูจน์กับฐานข้อมูลจริงที่ใช้งาน

**5) ยังไม่มี `LIMIT`:** `Search` ด้วยข้อความว่างคืน **ทุกแถว** ตอนมีสินค้าหลายหมื่นรายการ นี่เป็นปัญหาจริง (Agent ภายนอกเรียกได้เอง) เป็นช่องว่างที่รู้อยู่และตั้งใจเลื่อนไปทำ pagination ใน W2 พร้อมแก้ `Repository` interface (ถ้าแอบใส่ `LIMIT 100` ตอนนี้ ผลจะเงียบ ๆ ต่างจาก `MemoryRepository`)

### 5.4 `pgxpool` และ Repository

**Pool:**

```go
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil { return nil, fmt.Errorf("create connection pool: %w", err) }
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("reach database: %w", err)
	}
	return pool, nil
}
```

- Pool เก็บ connection ไว้จำนวนจำกัดแล้วให้ request ยืมใช้ **connection ของ PostgreSQL แต่ละตัวคือ process แยกฝั่ง server** จึงต้องให้ (ขนาด pool × จำนวน instance ของ API) ต่ำกว่า `max_connections` ของ server มาก ขนาด pool ปรับได้ใน DSN (เช่น `pool_max_conns`) **ตรวจชื่อพารามิเตอร์จากเอกสาร pgxpool ก่อนใช้** ผมไม่ได้ยืนยันในบทนี้
- `Ping` ตอนเริ่ม = **ล้มเร็ว** ถ้าฐานข้อมูลเข้าไม่ได้ ดีกว่าให้ request แรกของผู้ใช้เป็นตัวพบ
- error ของ `pgxpool.New` อาจมีส่วนของ DSN: **อย่า log DSN เอง** และตรวจว่า error ที่ print ไม่มีรหัสผ่านก่อน deploy

**Get — แปล error ของ driver เป็น error ของ domain:**

```go
func (r *Repository) Get(ctx context.Context, id string) (catalog.Product, error) {
	p, err := scanProduct(r.pool.QueryRow(ctx, getSQL, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return catalog.Product{}, catalog.ErrNotFound
		}
		return catalog.Product{}, wrapErr(ctx, "get product", err)
	}
	return p, nil
}
```

Service และ handler รู้จักแค่ `catalog.ErrNotFound` ถ้าปล่อย `pgx.ErrNoRows` ทะลุขึ้นไป `httpapi` จะต้อง import pgx และตอบ 500 แทน 404 (ตรงกับสิ่งที่บทที่ 1–2 สร้างไว้)

**Search — วงวนที่ต้องปิดให้ครบ:**

```go
rows, err = r.pool.Query(ctx, searchSQL, containsPattern(q))
if err != nil { return nil, wrapErr(ctx, "search products", err) }
defer rows.Close()                       // คืน connection ให้ pool; ลืม = connection รั่ว

result := []catalog.Product{}            // ไม่ใช่ nil → JSON เป็น [] ไม่ใช่ null
for rows.Next() {
	p, err := scanProduct(rows)
	if err != nil { return nil, wrapErr(ctx, "read product row", err) }
	result = append(result, p)
}
if err := rows.Err(); err != nil {       // Next() คืน false ทั้งตอนจบปกติและตอนพัง
	return nil, wrapErr(ctx, "search products", err)
}
```

`rows.Next()` ให้ `false` ได้สองสาเหตุ: อ่านครบ หรืออ่านพังกลางทาง (เช่น connection ขาด) มีแต่ `rows.Err()` ที่บอกได้ว่าเป็นอย่างไหน ถ้าไม่เช็ค คุณจะได้ผลลัพธ์ครึ่ง ๆ กลาง ๆ โดยไม่มี error

**Save — upsert:**

```sql
INSERT INTO products (id, name, description, price_satang, stock)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name, description = EXCLUDED.description,
    price_satang = EXCLUDED.price_satang, stock = EXCLUDED.stock,
    updated_at = now()
```

`created_at` ไม่ถูกแตะ `updated_at` ขยับ ตรวจจริงแล้ว (แก้ราคา+สต็อก `p3`, `updated_at > created_at`)

**`wrapErr` — ให้ context ทำงานทะลุถึงฐานข้อมูล:**

```go
func wrapErr(ctx context.Context, op string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s: %w", op, ctxErr)
	}
	return fmt.Errorf("%s: %w", op, err)
}
```

บทที่ 2 สร้าง `writeError` ที่ตอบ 503 เมื่อเจอ `context.DeadlineExceeded` ฟังก์ชันนี้ทำให้ได้ผลนั้นแน่นอน **ไม่ว่า driver จะห่อ error ของมันอย่างไร** (ผมไม่ได้ยืนยันว่า pgx ห่อด้วย `%w` หรือไม่) ถ้า context จบแล้ว สาเหตุจริงคือ context จึงรายงานอันนั้น ข้อแลกเปลี่ยน: ข้อความ error เดิมของ driver ถูกทิ้งในกรณีนี้

**ขอบเขตของ pgx:** import `pgx` มีแค่ 3 ไฟล์ (`repository.go`, `repository_test.go`, `main.go`) ที่เหลือของโปรเจกต์ไม่รู้ว่ามีฐานข้อมูล

### 5.5 Contract test

Interface กำหนดแค่ **ลายเซ็น** ของเมธอด ไม่ได้บอกว่า "ค้นหา" แปลว่าอะไร หรือหาไม่เจอแล้วคืนอะไร ถ้ามี implementation สองตัว การพิสูจน์ว่าแทนกันได้คือให้ **ทั้งสองผ่านชุดทดสอบชุดเดียวกัน**

`internal/catalog/repotest/repotest.go` ให้ฟังก์ชัน `Run(t, factory)` ที่ตรวจ:

- `Get`: พบ → ได้ค่าเดิมทุกฟิลด์, ไม่พบ → `ErrNotFound`
- `Search` 13 กรณี: ข้อความว่าง (ทั้งหมด เรียงตาม id), ไม่สนตัวพิมพ์, ค้นจากคำอธิบาย, ตัดช่องว่างหัวท้าย, `-` เป็นอักษรธรรมดา, ข้อความกลางคำ, ภาษาไทย, ไม่พบ → `[]` ไม่ใช่ `nil`, และ **`%`, `100%`, `_`, `a_b`, `\` เป็นตัวอักษรจริง**
- `Save`: เพิ่มใหม่, upsert ทับของเดิมโดยจำนวนแถวไม่เปลี่ยน
- context ที่ถูกยกเลิกแล้ว → ทั้ง `Get`/`Search`/`Save` ต้อง `errors.Is(err, context.Canceled)`

รันกับ `MemoryRepository` (**ผ่านจริง**, ใช้ test package ภายนอก `catalog_test` เพื่อเลี่ยง import cycle):

```
$ go test -race -count=1 -run TestMemoryRepositoryContract ./internal/catalog/
--- PASS: TestMemoryRepositoryContract
    --- PASS: .../Get_returns_the_stored_product
    --- PASS: .../Get_of_a_missing_id_returns_ErrNotFound
    --- PASS: .../Search  (13 subtests)
    --- PASS: .../Save_inserts_a_new_product
    --- PASS: .../Save_with_an_existing_id_replaces_it_(upsert)
    --- PASS: .../a_finished_context_is_reported_as_such
ok  	.../internal/catalog
```

รันกับ Postgres (**ยังไม่เคยรัน** ต้องมี pgx จริงและฐานข้อมูล):

```bash
go test -race -count=1 -v ./internal/postgres/
```

**กลไกความปลอดภัยของ test:** `newTestRepo` สั่ง `TRUNCATE products` ก่อนทุก test ซึ่งลบทุกแถว จึงตรวจก่อนว่าชื่อฐานข้อมูลลงท้าย `_test` ถ้าไม่ใช่จะ `t.Fatalf("refusing to TRUNCATE...")` กันเผลอชี้ไปฐานข้อมูลพัฒนาหรือ production และ test ไม่ใช้ `t.Parallel()` เพราะทุก test ใช้ตารางเดียวกัน

`TestDatabaseRejectsInvalidData` พิสูจน์ว่า CHECK constraint ทั้ง 4 ตัวกันข้อมูลผิดได้จริงแม้ข้าม Service

**ผลทางการเรียนรู้:** ผมไม่ต้องเขียน test ซ้ำสำหรับ Postgres เลย เมื่อถึงบทที่ 5 สัปดาห์ที่ 3 (Cart) repository ใหม่ทุกตัวจะได้ contract suite ของตัวเองในรูปแบบเดียวกัน

### 5.6 ต่อสายใน `main.go`

```go
store := flag.String("store", "memory", `"memory" (lost on exit) or "postgres" (needs DATABASE_URL)`)
...
repo, closeStore, err := openStore(ctx, *store, logger)
if err != nil { return err }
defer closeStore()          // ← รันหลัง srv.Shutdown เพราะ defer ทำงานย้อนกลับ
svc := catalog.NewService(repo)
```

3 จุดที่ตั้งใจ:

1. **เลือก store แบบชัดเจนด้วย flag** ไม่ใช่ "มี `DATABASE_URL` ก็ใช้ Postgres ไม่มีก็ใช้ memory" เพราะการถอยไปใช้ memory แบบเงียบ ๆ ตอนลืมตั้งตัวแปรใน production จะทำให้ข้อมูลหายตอนรีสตาร์ทโดยไม่มีใครรู้ ถ้าเลือก `postgres` แล้วไม่มี `DATABASE_URL` โปรแกรมจะหยุดพร้อมข้อความที่ชัดเจน
2. **`defer closeStore()` อยู่ก่อน `srv.Shutdown`** ในโค้ด แต่ defer ทำงานตอน `run` จบ คือหลัง `Shutdown` รอ request ที่ค้างอยู่จนเสร็จ ถ้าปิด pool ก่อน request เหล่านั้นจะพัง (นี่คือเหตุผลที่บทที่ 2 แยก `run()` ออกจาก `main()`)
3. **`ctx` สร้างก่อนเปิดฐานข้อมูล** Ctrl+C ระหว่างรอเชื่อมต่อจึงหยุดได้ทันที

**`Service` กับ handler ทั้งหมดไม่ถูกแก้** นี่คือผลตอบแทนของบทที่ 1

### 5.7 Checklist: ยืนยันบทนี้บนเครื่องคุณ

ทำตามลำดับ และบอกผมเมื่อขั้นใดไม่ตรงกับ "ผลที่ควรได้":

| # | คำสั่ง | ผลที่ควรได้ |
|---|---|---|
| 1 | `docker compose up -d db` แล้ว `docker compose ps` | `db` ขึ้นสถานะ `healthy` |
| 2 | `export DATABASE_URL=...` แล้ว `scripts/migrate.sh` | `applying 0001_create_products` / `done: 1 migration(s) applied` |
| 3 | `scripts/migrate.sh` อีกครั้ง | `done: 0 migration(s) applied` |
| 4 | `psql "$DATABASE_URL" -f scripts/seed.sql` แล้ว `psql "$DATABASE_URL" -c 'select id from products order by id'` | `p1`, `p2`, `p3` |
| 5 | `DATABASE_URL="$TEST_DATABASE_URL" scripts/migrate.sh` | `done: 1 migration(s) applied` (บน `marketplace_test`) |
| 6 | `go get github.com/jackc/pgx/v5 && go mod tidy` แล้ว `go version` | ไม่มี error; จด **เวอร์ชัน pgx** ที่ได้จาก `go.mod` |
| 7 | `gofmt -l . ; go vet ./...` | **ไม่มี output** (ถ้า `vet` ฟ้อง ส่งข้อความมาให้ผม นี่คือจุดที่ signature ของ pgx ที่ผมยังไม่ยืนยันอาจผิด) |
| 8 | `go test -race -count=1 ./...` | ทุกแพ็กเกจ `ok`; แพ็กเกจ `postgres` รัน integration test จริงเมื่อตั้ง `TEST_DATABASE_URL` (ตรวจด้วย `-v` ว่าไม่มี `SKIP`) |
| 9 | `go run ./cmd/api -store postgres` | log `connected to PostgreSQL` และ `listening` |
| 10 | `curl -s 'localhost:8080/products?in_stock=true'` | JSON เหมือนบทที่ 2: `p1` และ `p3` |
| 11 | `psql "$DATABASE_URL" -c "update products set stock = 0 where id='p3'"` แล้ว curl ซ้ำ | เหลือแค่ `p1` |
| 12 | Ctrl+C แล้วรันใหม่ แล้ว curl ซ้ำ | ยังเหลือแค่ `p1` (ข้อมูลอยู่รอด ต่างจาก `-store memory`) |
| 13 | `go run ./cmd/api` (ไม่ใส่ flag) | log `WARN ... in-memory store` และข้อมูลกลับเป็นค่าเริ่มต้น |
| 14 | `go run ./cmd/api -store postgres` โดยไม่ตั้ง `DATABASE_URL` | ออกพร้อม `error: -store=postgres needs the DATABASE_URL environment variable` |

ขั้น 8 ถ้ามี test ใดล้ม ให้ส่งผลมาทั้งหมด เพราะ contract suite จะบอกว่า Postgres ต่างจาก Memory ตรงไหน นั่นคือจุดประสงค์ของมัน

## 6. ผลที่ควรได้

ขั้น 10 (ยังไม่ได้จับจริง คาดว่าเหมือนบทที่ 2 เพราะ handler และ Service ไม่เปลี่ยน):

```json
{"items":[{"id":"p1","name":"Wireless Headphones","description":"Bluetooth, noise cancelling","price_satang":189000,"stock":5,"in_stock":true},{"id":"p3","name":"USB-C Charger","description":"65W fast charging","price_satang":99000,"stock":12,"in_stock":true}]}
```

## 7. Common Mistakes

| ความผิดพลาด | อาการ | วิธีที่ถูก |
|---|---|---|
| ต่อสตริงเป็น SQL ด้วย `fmt.Sprintf` / `+` | **SQL injection** | ค่าคงที่ SQL + `$1, $2` เสมอ |
| ไม่ escape `%` `_` ใน `ILIKE` | ผู้ใช้ค้น `%` ได้ทุกแถว | `containsPattern` (ทดสอบแล้ว: ได้ `p1..p5`) |
| ลืม `defer rows.Close()` | connection รั่ว จน pool หมดแล้วทุก request ค้าง | `defer rows.Close()` ทันทีหลัง `Query` |
| ไม่เช็ค `rows.Err()` หลังวงวน | ได้ผลลัพธ์ครึ่งเดียวโดยไม่มี error | เช็คทุกครั้ง |
| ปล่อย `pgx.ErrNoRows` ขึ้นไปถึง handler | 404 กลายเป็น 500 | แปลเป็น `catalog.ErrNotFound` ใน repository |
| แก้ migration ที่ apply ไปแล้ว | schema ต่างกันระหว่างเครื่อง | migration ใหม่ |
| `CREATE INDEX CONCURRENTLY` ใน `migrate.sh` | ล้มทันที (ทดสอบแล้ว) | ต้องรันนอก transaction: ใช้เครื่องมือที่รองรับ หรือรันด้วยมือ |
| เก็บเงินด้วย `float` / `NUMERIC` ที่ไม่ได้ตั้งใจ | ยอดคลาดเคลื่อน | `BIGINT` หน่วยสตางค์ |
| รัน test ชี้ฐานข้อมูลพัฒนา | `TRUNCATE` ลบข้อมูลทั้งหมด | ฐานข้อมูล `_test` + ตัวกัน |
| log `DATABASE_URL` | รหัสผ่านหลุดเข้า log | log ว่า "connected" เท่านั้น |
| ปิด pool ก่อน `Shutdown` | request ที่ค้างพัง | `defer` ใน `run()` |
| ผล "เหมือนกัน" โดยไม่ได้ทดสอบกับ DB จริง | ต่างกันที่ locale (ตัวอย่าง `É`) | contract test กับฐานข้อมูลที่ใช้จริง |
| ขนาด pool × instance เกิน `max_connections` | `too many connections` | วางแผนขนาดตามจำนวน instance |

## 8. Security Considerations

- **Parameterized query เท่านั้น** ไม่มี SQL ที่ประกอบจากข้อมูลผู้ใช้ (ข้อมูลจาก Agent ภายนอกถือเป็นข้อมูลผู้ใช้)
- **ข้อความ error ของ Postgres มีค่าของแถว** (ตรวจแล้ว) ห้ามส่งถึง client; log ต้องคิดแบบข้อมูลที่อาจเป็น PII
- **DSN คือความลับ:** ห้าม log, ห้าม commit; รหัสผ่าน `dev` ใน compose ใช้ได้เฉพาะเครื่องพัฒนาและพอร์ตเปิดที่ `127.0.0.1` เท่านั้น production ใช้ secret manager (W8)
- **สิทธิ์น้อยที่สุด (ยังไม่ทำ):** ตอนนี้แอปเชื่อมต่อด้วยเจ้าของฐานข้อมูล production ควรแยกบทบาท "รัน migration" (มีสิทธิ์ DDL) กับบทบาท "แอป" (มีแค่ `SELECT/INSERT/UPDATE` บนตารางที่ต้องใช้) เพื่อให้ช่องโหว่ในแอปทำลายตารางไม่ได้
- **ผลลัพธ์ไม่จำกัดขนาด:** `Search` คืนทุกแถวได้ (หัวข้อ 5.3 ข้อ 5) เป็นช่องว่างด้านการป้องกันบริการล่ม ที่ต้องแก้ด้วย pagination ใน W2
- **ตัวกัน `TRUNCATE`** ในโค้ด test (ชื่อฐานข้อมูลต้องลงท้าย `_test`)
- **ข้อมูลชนิดไหนก็ผ่าน CHECK constraint ไม่ได้ถ้าผิดกฎ:** ตาข่ายนิรภัยเมื่อ Service ถูกข้ามหรือมี bug

## 9. Exercise — Migration 0002

เป้าหมาย: เพิ่มคอลัมน์ `category` โดยไม่แตะ `0001` และรู้ว่าทำได้ปลอดภัยบนตารางใหญ่

1. เขียน `migrations/0002_add_category.sql` ที่เพิ่ม `category TEXT NOT NULL DEFAULT 'general'` และสร้าง index ธรรมดา (B-tree) บนคอลัมน์นั้น
2. รัน `scripts/migrate.sh` และยืนยันว่ารัน `0002` อย่างเดียว (ไม่รัน `0001` ซ้ำ)
3. **พิสูจน์ว่าตารางไม่ถูกเขียนใหม่:** บนฐานข้อมูลที่มีสินค้าอย่างน้อยหลักแสนแถว บันทึก `SELECT relfilenode FROM pg_class WHERE relname = 'products'` ก่อนและหลัง รัน migration ถ้าตัวเลขเหมือนเดิมแปลว่าไม่ถูกเขียนใหม่ (ใส่ข้อมูลทดสอบด้วย `INSERT ... SELECT ... FROM generate_series(1, 200000)` บนฐานข้อมูลแยก)
4. **คำถามคิดต่อ:** (ก) ทำไมไม่แก้ `0001` ตรง ๆ ทั้งที่ยังไม่มีใครใช้ production (ข) ถ้าตารางมีหลายร้อยล้านแถวและต้องสร้าง index โดยไม่ล็อกการเขียน ต้องทำอย่างไร และตัวรัน `migrate.sh` ทำให้ทำไม่ได้เพราะอะไร

<details>
<summary>เฉลย (ลองทำเองก่อน — SQL ทดสอบจริงบน PostgreSQL 16.15)</summary>

```sql
-- 0002_add_category
-- ค่า DEFAULT ที่เป็นค่าคงที่ทำให้เป็นการเปลี่ยน metadata อย่างเดียวบน PostgreSQL 11+:
-- แถวเดิมไม่ถูกเขียนใหม่ จึงเร็วแม้ตารางจะใหญ่
ALTER TABLE products ADD COLUMN category TEXT NOT NULL DEFAULT 'general';
CREATE INDEX products_category_idx ON products (category);
```

ผลที่รันจริง (ฐานข้อมูลแยก, 200,000 แถว):

```
applying 0002_add_category
done: 1 migration(s) applied        (real 0m0.188s รวมการเชื่อมต่อ)
relfilenode before=16694 after=16694   ← เลขเดิม = ตารางไม่ถูกเขียนใหม่
general|200000                         ← ทุกแถวได้ค่าเริ่มต้นแล้ว
```

(ถ้ารัน `scripts/migrate.sh` อีกครั้งจะแสดง `done: 0 migration(s) applied`; `0001` ไม่ถูกรันซ้ำ)

**ตอบข้อ (ก):** migration ที่ apply แล้วบนเครื่องใดเครื่องหนึ่ง (รวมเครื่องของคุณเอง) ถือว่า "เกิดขึ้นแล้ว" การแก้ไฟล์เดิมทำให้เครื่องที่ apply ไปแล้วไม่รู้เรื่อง (ตัวรันข้ามเพราะมีเวอร์ชันในตาราง) schema จึงต่างกันแบบเงียบ ๆ จุดนี้คือเหตุผลของกฎ forward-only

**ตอบข้อ (ข):** ใช้ `CREATE INDEX CONCURRENTLY` ซึ่ง **ห้ามอยู่ใน transaction** (ทดสอบแล้ว: `ERROR: CREATE INDEX CONCURRENTLY cannot run inside a transaction block`) แต่ `migrate.sh` ครอบทุกไฟล์ด้วย `BEGIN/COMMIT` จึงทำไม่ได้ ทางออก: ใช้เครื่องมือ migration ที่รองรับการปิด transaction ต่อไฟล์ (ตรวจเอกสารของ golang-migrate/goose) หรือรัน statement นั้นด้วยมือแล้วบันทึกเวอร์ชันเอง

</details>

## 10. Knowledge Check

**1. ทำไม `postgres.Repository.Get` จึงคืน `catalog.ErrNotFound` แทนที่จะปล่อย `pgx.ErrNoRows` ขึ้นไปตรง ๆ**
- A. `pgx.ErrNoRows` ใช้กับ `Query` เท่านั้น
- B. เพื่อให้ Service และ handler ไม่ต้องรู้จัก pgx และ `errors.Is(err, catalog.ErrNotFound)` ที่บทที่ 2 ใช้ตอบ 404 ทำงานกับทุก implementation
- C. เพื่อให้เร็วขึ้น
- D. เพราะ `pgx.ErrNoRows` ไม่ใช่ error

<details><summary>เฉลย</summary>B — repository คือชั้นที่แปลความหมายของ driver เป็นภาษาของ domain ถ้ารั่วขึ้นไป handler จะตอบ 500 แทน 404 และ httpapi ต้อง import pgx</details>

**2. ผู้ใช้ค้นหาข้อความ `%` ถ้าไม่ escape แล้วส่ง `'%' || $1 || '%'` ให้ `ILIKE` จะเกิดอะไรขึ้น และตรวจพบจริงในบทนี้ว่าอย่างไร**

<details><summary>เฉลย</summary>pattern กลายเป็น <code>%%%</code> ซึ่งตรงกับทุกแถว ผลจริงในข้อมูลตัวอย่างคือ <code>p1,p2,p3,p4,p5</code> แทนที่จะเป็น <code>p4</code> ("100% Cotton Tee") เท่านั้น นี่ไม่ใช่ SQL injection (ค่ายังเป็นพารามิเตอร์) แต่ทำให้พฤติกรรมต่างจาก MemoryRepository และเปิดช่องให้สั่ง query ที่ไล่ทั้งตารางได้ง่าย</details>

**3. ถูกหรือผิด: หลังวงวน `for rows.Next()` ถ้าวงจบลงโดยไม่มี panic แปลว่าอ่านผลครบทุกแถวแล้ว**

<details><summary>เฉลย</summary>ผิด — <code>Next()</code> คืน <code>false</code> ทั้งเมื่อหมดแถวและเมื่ออ่านพัง (เช่น connection ขาดกลางทาง) ต้องเช็ค <code>rows.Err()</code> ทุกครั้งหลังวงวน ไม่งั้นจะได้ผลลัพธ์ที่ขาดโดยไม่มี error</details>

**4. Service ตรวจ `price > 0` อยู่แล้ว ทำไมยังมี `CHECK (price_satang > 0)` ใน DB**

<details><summary>เฉลย</summary>เป็นตาข่ายนิรภัยกรณีที่ข้าม Service (bug, สคริปต์ import, บริการอื่นในอนาคต) Service ให้ข้อความ error ที่ดีและมาก่อน DB constraint ให้การรับประกันขั้นสุดท้ายว่าข้อมูลผิดกฎจะไม่เข้าตาราง และการชน constraint ใน production ถือเป็น bug ที่ต้อง log (ตอบ 500) ไม่ใช่ข้อผิดพลาดของผู้ใช้ (ผมทดสอบแล้วว่าทั้ง 4 constraint ปฏิเสธข้อมูลผิดจริง)</details>

**5. ทำไมต้องรัน contract suite ชุดเดียวกันกับทั้ง `MemoryRepository` และ `PostgresRepository` แทนที่จะเขียน test แยกกัน**

<details><summary>เฉลย</summary>Interface กำหนดแค่ลายเซ็น ไม่ได้กำหนดพฤติกรรม ("ค้นหา" แปลว่าอะไร, ตัดช่องว่างไหม, ไม่พบคืนอะไร) ชุดเดียวกันทำให้พฤติกรรมที่ <code>Service</code> พึ่งพาเป็นสัญญาที่ตรวจได้ และเมื่อ implementation ใหม่เพิ่มเข้ามาก็ได้การตรวจเดียวกันฟรี นอกจากนี้ยังช่วยค้นพบความต่างที่ไม่คาดคิด เช่นเรื่อง locale ของ <code>ILIKE</code></details>

**6. เพื่อนร่วมทีมรัน `0003` ไปแล้วและคุณเพิ่งเห็นว่ามีคำสะกดผิดในชื่อคอลัมน์ ควรทำอย่างไร**

<details><summary>เฉลย</summary>เขียน migration <code>0004</code> ใหม่ที่เปลี่ยนชื่อคอลัมน์ ห้ามแก้ <code>0003</code> เพราะเครื่องที่ apply ไปแล้วจะข้ามไฟล์นั้น (มีเวอร์ชันบันทึกไว้) schema ของแต่ละเครื่องจึงต่างกันโดยไม่มีใครรู้</details>

**7. `wrapErr` ตรวจ `ctx.Err()` ก่อนห่อ error ของ driver เพื่ออะไร**

<details><summary>เฉลย</summary>เพื่อให้ <code>errors.Is(err, context.DeadlineExceeded)</code> และ <code>context.Canceled</code> ใช้ได้แน่นอนที่ชั้น HTTP (503 / ไม่ตอบ) โดยไม่ต้องพึ่งว่า driver จะห่อ error ของ context ไว้อย่างไร (ผมไม่ได้ยืนยันกับ pgx จริง) ข้อแลกเปลี่ยนคือข้อความเดิมของ driver ถูกทิ้งเมื่อ context จบแล้ว</details>

## 11. References

เฉพาะแถวที่มี "เปิดอ่านแล้ว" คือหน้าที่ผมเปิดอ่านจริงใน session นี้ แถวอื่นเป็นเอกสารที่คุณควรอ่านเอง

| แหล่ง | ใช้ยืนยันอะไร | สถานะ |
|---|---|---|
| [PostgreSQL Versioning Policy](https://www.postgresql.org/support/versioning) | รุ่นที่ซัพพอร์ต: 19.0 (19 พ.ย. 2026), 18.7, 16.16 (ซัพพอร์ตถึง 9 พ.ย. 2028) | เปิดอ่านแล้ว 2026-12-04 |
| [pgx v5 บน pkg.go.dev](https://pkg.go.dev/github.com%2Fjackc%2Fpgx%2Fv5) | ต้องใช้ Go 1.25+; มี `ErrNoRows`, `CollectRows`, `RowToStructByName`, `BeginFunc`; แสดง v5.13.0 (11 พ.ย. 2026) พร้อมคำเตือนว่าอาจไม่ใช่รุ่นล่าสุด | เปิดอ่านแล้ว 2026-12-04 (ตัดเนื้อหาบางส่วน) |
| [pgx releases (GitHub)](https://github.com/jackc/pgx/releases) | หมายเหตุ breaking changes ของ v5.11.0 (DSN แบบ URI ตาม libpq ฯลฯ) | เปิดอ่านแล้ว 2026-12-04 (เห็นเฉพาะ v5.11.0) |
| เอกสาร `pgxpool` (pkg.go.dev) | signature ของ `New`, `Query`, `QueryRow`, `Exec`, ชื่อพารามิเตอร์ pool ใน DSN | **ยังไม่ได้ยืนยัน** (เปิดไม่ได้ใน session นี้) |
| เอกสาร PostgreSQL: `pg_trgm`, `CREATE INDEX`, `LIKE` | ข้อจำกัด pattern สั้น, `ESCAPE`, trusted extension | **ยังไม่ได้เปิดอ่านซ้ำ** (พฤติกรรมที่อ้างในบทที่ตรวจเองมีระบุไว้ว่ารันจริง) |
| เอกสารของ golang-migrate / goose | การปิด transaction ต่อไฟล์, locking | **ยังไม่ได้เปิดอ่าน** |

---

**บทถัดไป:** บทที่ 4 — `POST /products` กับ request validation: อ่าน JSON body อย่างปลอดภัย (`http.MaxBytesReader`, ปฏิเสธฟิลด์แปลกปลอม), สร้าง ID ฝั่งเซิร์ฟเวอร์, ตอบ `201` พร้อม `Location`, และเริ่ม OpenAPI spec รวมถึง pagination ที่ปิดช่องว่างเรื่อง `Search` ไม่จำกัดขนาด (ถ้าคุณยืนยันขั้นตอนใน 5.7 ผ่านแล้ว บทที่ 4 จะต่อยอดโดยไม่ต้องรอ)
