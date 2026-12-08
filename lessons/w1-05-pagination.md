---
id: w1-05-pagination
phase: go-backend
week: 1
title: "Pagination แบบ keyset: ทำให้ GET /products ไม่ล่มเมื่อข้อมูลโต"
tier: must
estimated_hours: 3.5
prerequisites: [w1-03-postgresql-pgx, w1-04-post-products-validation-openapi]
capstone_milestone: M1
outcome: "GET /products คืนทีละหน้าด้วย limit + next_cursor, Repository/Service/HTTP/Postgres/OpenAPI เปลี่ยนไปพร้อมกัน และ contract suite พิสูจน์ว่า Memory กับ Postgres ให้ผลตรงกัน"
tested_with: "SQL: PostgreSQL 16.15 · Go ที่ไม่พึ่ง pgx: go1.24.7 · โค้ดที่ import pgx: คอมไพล์กับ stub เท่านั้น"
last_verified: 2026-12-08
---

# บทที่ 5 — Pagination

ปัญหาที่ผมบันทึกไว้ตั้งแต่บทที่ 3: `GET /products` คืน **ทุกแถว** สินค้าหลักหมื่นรายการ = response หลาย MB ต่อครั้ง และ Agent ภายนอกเรียกได้ไม่จำกัด บทนี้ปิดช่องนั้น และเป็นบทแรกที่ต้องเปลี่ยน `Repository` interface ซึ่งเป็นการทดสอบจริงว่าสถาปัตยกรรมของเรารับการเปลี่ยนแปลงได้ไหม

## สถานะการทดสอบ

| ส่วน | สถานะ | หลักฐาน |
|---|---|---|
| `catalog` (SearchParams, Memory, Service) | ✅ | `go vet`, `gofmt`, `go test -race -count=3` |
| Contract suite ใหม่ (10 กรณี paging) กับ `MemoryRepository` | ✅ | ผ่านจริง (รวม 31 subtests ที่ PASS) |
| `httpapi` (limit, cursor, error) | ✅ | test ผ่าน + `curl` กับ server ชั่วคราวแบบ memory: เดินครบ 3 หน้า |
| **SQL ใหม่ของ Postgres** | ✅ | ดึงค่าคงที่ `searchSQL`/`searchAllSQL` จากซอร์สแล้วรันบน **PostgreSQL 16.15 จริง** ผ่านครบ 24 กรณี (13 กรณีค้นหาเดิม + paging + in_stock + การแทรกแถวระหว่างเปิดหน้า) |
| EXPLAIN keyset vs OFFSET | ✅ | 200,000 แถว ผลในหัวข้อ 5 |
| `internal/postgres/repository.go` (โค้ด Go) | ⚠️ | **คอมไพล์ผ่านกับ stub ของ pgx ที่ผมเขียนเอง** (รวม `cmd/api` และ test) ยังไม่เคยคอมไพล์กับ pgx จริง |
| Integration test กับ Postgres (`go test ./internal/postgres`) | ⚠️ **ยังไม่เคยรัน** | ต้องมี pgx + ฐานข้อมูล |
| การส่ง `int` ให้ `LIMIT $n` ผ่าน pgx | ⚠️ ไม่ได้ยืนยัน | ปกติ pgx แปลง `int` เป็นชนิดเลขของ Postgres ได้ แต่ผมยังไม่ได้รันเอง |
| `openapi.yaml` | ⚠️ | YAML อ่านได้ และมีพารามิเตอร์/ฟิลด์ใหม่ ยังไม่ผ่านตัวตรวจ OpenAPI จริง |

**ผมยังไม่ได้รับผลของ checklist บทที่ 3 (หัวข้อ 5.7) จากคุณ** บทนี้จึงสร้างบนโค้ด pgx ที่ยังไม่ผ่านการยืนยันบนเครื่องจริง ถ้าขั้น 7–8 ของ checklist นั้นล้ม ให้ส่งผลมา เพราะส่วนที่ผมแก้ในบทนี้ (`Search` ของ Postgres) อยู่ในไฟล์เดียวกัน

## 1. Learning Objectives

1. อธิบายได้ว่าทำไมไม่ควรคืนทั้งตาราง และเลือกค่าเริ่มต้น/ค่าสูงสุดของขนาดหน้าได้อย่างมีเหตุผล
2. เปรียบเทียบ OFFSET กับ keyset pagination: ต้นทุน และความถูกต้องเมื่อข้อมูลเปลี่ยนระหว่างอ่าน
3. ออกแบบ cursor แบบ opaque และรู้ว่า "ไม่ได้เข้ารหัส" ไม่เท่ากับ "ปลอดภัย" ในกรณีใด
4. ใช้เทคนิค "ขอเกินหนึ่งแถว" เพื่อรู้ว่ามีหน้าถัดไปโดยไม่ต้อง `COUNT(*)`
5. เข้าใจว่าทำไมการกรอง (`in_stock`) ต้องเกิด **ก่อน** `LIMIT` และต้องย้ายลงไปที่ Repository
6. เปลี่ยน interface หนึ่งตัวแล้วแก้ทุกชั้นที่เกี่ยวข้อง โดยมี contract test กับ compiler นำทาง

## 2. ทำไมไม่คืนทั้งหมด และทำไมไม่ใช้ OFFSET

| | OFFSET/LIMIT | **Keyset (บทนี้)** |
|---|---|---|
| ตัวอย่าง | `ORDER BY id OFFSET 100000 LIMIT 20` | `WHERE id > $last ORDER BY id LIMIT 20` |
| ต้นทุน | อ่านแล้วทิ้ง 100,000 แถวก่อน (ยิ่งลึกยิ่งช้า) | กระโดดไปตำแหน่งผ่าน index โดยตรง (คงที่) |
| แทรกแถวใหม่ระหว่างอ่าน | แถวเลื่อน → **หน้าถัดไปซ้ำแถวเดิม** หรือข้ามแถว | ไม่กระทบ |
| ข้ามไปหน้า N ตรง ๆ | ได้ | **ไม่ได้** (ต้องเดินทีละหน้า) |
| ยอดรวมทั้งหมด | ต้อง `COUNT(*)` แยก | ไม่มี |

**ตัวเลขจริง** (PostgreSQL 16.15, ตาราง 200,000 แถว, `EXPLAIN (ANALYZE)` ครั้งเดียวบนตารางที่อุ่นแล้ว: ใช้ดูสัดส่วน ไม่ใช่ benchmark):

```
keyset  (id > 'p_00100000' ... LIMIT 21):
  Index Only Scan using products_pkey   Index Cond: (id > 'p_00100000')
  actual rows=21        Execution Time: 0.039 ms

OFFSET 100000 LIMIT 21:
  Index Only Scan using products_pkey   (ไม่มี Index Cond)
  actual rows=100021    Execution Time: 8.720 ms
```

Keyset อ่าน 21 แถว; OFFSET อ่าน **100,021 แถว** เพื่อคืน 21 ข้อมูลที่ได้ตรงกับหลักการ แต่ตัวเวลาอย่ายึดเป็นค่าจริง

**ข้อแลกเปลี่ยนที่ต้องรับ:** ไม่มี "หน้า 7 จาก 120" และไม่มียอดรวม สำหรับ API ที่ Agent และ UI แบบ "โหลดเพิ่ม" ใช้ ซึ่งเดินต่อเนื่อง นี่คือข้อแลกเปลี่ยนที่ยอมรับได้ ถ้าวันหนึ่ง UI ต้องการเลขหน้า ให้พิจารณาใหม่

**ข้อกำหนดของ keyset:** ต้องเรียงด้วยคอลัมน์ที่ **ไม่ซ้ำและเปรียบเทียบได้** `id` เป็น primary key จึงเข้าเงื่อนไข ถ้าจะเรียงด้วยราคา (ซ้ำได้) ต้องใช้คู่ `(price, id)` ซึ่งซับซ้อนกว่า (นอกขอบเขตบทนี้)

## 3. ออกแบบ interface ใหม่

```go
type SearchParams struct {
	Query       string
	InStockOnly bool   // ← ย้ายมาจาก Service
	AfterID     string // "" = เริ่มต้น; ไม่งั้นเฉพาะ id > AfterID
	Limit       int    // ต้อง >= 1
}

type Repository interface {
	Get(ctx context.Context, id string) (Product, error)
	Search(ctx context.Context, p SearchParams) ([]Product, error)
	Save(ctx context.Context, p Product) error
}
```

สองการตัดสินใจที่สำคัญ:

**(1) `InStockOnly` ย้ายลงมาที่ Repository** บทที่ 1 กรองสินค้าหมดสต็อกใน Service หลังได้ผลลัพธ์ ถ้าทำแบบนั้นร่วมกับ `LIMIT` จะผิด: ดึง 20 แถว แล้วกรองทิ้ง 6 แถว → ได้หน้าที่มี 14 รายการ (หรือ **ว่างเปล่า** ทั้งที่ยังมีสินค้าตรงเงื่อนไขอีกมาก) การกรองต้องเกิดก่อน `LIMIT` ซึ่งทำได้ที่ฐานข้อมูลเท่านั้น (test `InStockOnly is applied before the limit` พิสูจน์พฤติกรรมนี้กับทั้งสอง implementation)

**(2) `Limit < 1` เป็น error** ไม่ใช่ "ไม่จำกัด" ถ้า 0 แปลว่าไม่จำกัด วันหนึ่งใครสักคนลืมตั้งค่าแล้วเรากลับไปคืนทั้งตาราง การทำให้ผิดแล้วดังดีกว่าผิดแล้วเงียบ

**Service** กำหนดนโยบาย (Repository ทำตามที่ถูกสั่ง):

```go
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)
```

- `Limit == 0` → 20 (ไม่ส่งมา = ค่าเริ่มต้น); `< 0` หรือ `> 100` → `ValidationError` ที่ฟิลด์ `limit`
- 20/100 เป็นค่าที่ผมเลือกเอง ไม่ได้มาจากมาตรฐาน ปรับได้เมื่อมีข้อมูลการใช้งานจริง

**เทคนิค "ขอเกินหนึ่งแถว":**

```go
rows, err := s.repo.Search(ctx, SearchParams{..., Limit: limit + 1})
page := Page{Items: rows}
if len(rows) > limit {              // มีแถวที่ 21 → มีหน้าถัดไปแน่นอน
	page.Items = rows[:limit]
	page.NextAfter = page.Items[limit-1].ID
}
```

ไม่ต้องรัน `COUNT(*)` (ช้าบนตารางใหญ่) และไม่เกิดกรณี "หน้าสุดท้ายพอดี 20 รายการแล้ว client ได้ cursor ไปเจอหน้าว่าง" (test `a page that exactly fills the limit has no next page`)

## 4. Cursor แบบ opaque

```go
func encodeCursor(afterID string) string { return base64.RawURLEncoding.EncodeToString([]byte(afterID)) }
```

ตัวอย่างจริง: `limit=2` หน้า 1 ได้ `next_cursor: "cDI"` (= base64url ของ `p2`)

- **Opaque โดยเจตนา** client ต้องส่งกลับตามที่ได้รับ ห้ามประกอบเอง วันหนึ่งเราเปลี่ยนเนื้อใน cursor (เช่นเพิ่มคีย์เรียงลำดับ) ได้โดยไม่ทำ client พัง
- **base64 ไม่ใช่การป้องกัน** ใครก็ decode/แก้ได้ ในที่นี้ไม่เป็นไรเพราะ cursor แค่บอกว่า "ต่อจาก id นี้" ซึ่ง client ขอได้อยู่แล้ว ถ้า cursor มีข้อมูลที่ห้ามแก้ (เช่น สิทธิ์ของผู้ใช้) ต้อง **เซ็นลายเซ็น** (HMAC) ก่อน
- cursor ที่ decode ไม่ได้ → **400** (ฟอร์แมตผิด) ส่วน `limit` นอกช่วง → **422** (อ่านเข้าใจแต่ผิดกฎ) ตามหลักเดียวกับบทที่ 4
- `cursor=` ว่าง = หน้าแรก
- **cursor ใช้ได้กับ `q`/`in_stock` ชุดเดิมเท่านั้น** ถ้า client เปลี่ยนตัวกรองกลางทางผลก็ยังถูกต้อง (แค่เป็น "ผลของตัวกรองใหม่ ต่อจาก id นั้น") เราไม่ผูก cursor กับตัวกรอง และ OpenAPI ระบุให้ส่งชุดเดิม

**รูปแบบ response:**

```json
{"items":[ ... ],"next_cursor":"cDI"}     // หน้ากลาง
{"items":[ ... ],"next_cursor":null}      // หน้าสุดท้าย
```

`next_cursor` มีอยู่ **เสมอ** (เป็น `null` ที่หน้าสุดท้าย) ไม่ใช่หายไป ให้ client เช็คง่ายและ schema คงที่ (บทที่ 2 ห่อ array ด้วย object ไว้แล้วเพื่อวันนี้ — เพิ่มฟิลด์ได้โดยไม่ทำ client เก่าพัง)

## 5. SQL

```sql
-- ไม่มีคำค้น
SELECT ... FROM products
WHERE id > $1 AND (NOT $2 OR stock > 0)
ORDER BY id
LIMIT $3

-- มีคำค้น
SELECT ... FROM products
WHERE (name ILIKE $1 ESCAPE '\' OR description ILIKE $1 ESCAPE '\')
  AND id > $2 AND (NOT $3 OR stock > 0)
ORDER BY id
LIMIT $4
```

- **วงเล็บรอบ `OR` สำคัญมาก** ถ้าลืม `AND` ผูกแน่นกว่า `OR` เงื่อนไข `id > ...` และ `stock > 0` จะใช้กับ `description` เท่านั้น แล้วผลจะผิดแบบเงียบ ๆ (test `instock + query matching desc only` ตรวจแล้วว่าค้นด้วยคำที่ตรงเฉพาะคำอธิบายของสินค้าหมดสต็อกได้ผลว่าง)
- **ทำไมสอง statement ไม่รวมเป็นอันเดียวด้วย `$1 = '' OR name ILIKE $1`:** ผมคาดว่า (จากความรู้เรื่อง generic plan ของ PostgreSQL ไม่ได้ทดสอบ) รูปแบบ "เงื่อนไขเป็นทางเลือก" อาจทำให้ planner ใช้ trigram index ไม่ได้เมื่อสลับไปใช้ generic plan การแยกสอง statement ตัดความเสี่ยงนั้น ราคาคือโค้ดซ้ำเล็กน้อย
- `ORDER BY id` ใน SQL กับ `sort.Slice` ใน Memory ต้องให้ลำดับตรงกัน: ข้อมูลทดสอบเป็น ASCII ล้วน ผลตรง **แต่การเรียงสตริงใน PostgreSQL ขึ้นกับ collation ของฐานข้อมูล** (ฐานทดสอบของผมเป็น `C.UTF-8`) ฐานที่ตั้ง locale อื่น (เช่น `en_US.UTF-8`) อาจเรียง `p1` กับ `p_...` ต่างจากการเทียบไบต์ของ Go ผมไม่ได้ทดสอบเรื่องนี้ ภายใน Postgres เองยังสอดคล้อง (ทั้ง `ORDER BY` และ `id > $n` ใช้ collation เดียวกัน) แต่ Memory กับ Postgres อาจเรียงต่างกันสำหรับ ID ที่หน้าตาต่างกันมาก ถ้ามีรูปแบบ ID เดียว (ทุกตัวเป็น `p_`+hex) ผลจะตรง
- ค่า `AfterID` ว่าง: `id > ''` เป็นจริงกับทุกแถว เพราะตารางมี `CHECK (id <> '')`

โค้ด Go ฝั่ง Postgres เปลี่ยนเล็กน้อย:

```go
func (r *Repository) Search(ctx context.Context, p catalog.SearchParams) ([]catalog.Product, error) {
	if p.Limit < 1 { return nil, fmt.Errorf("search products: limit must be at least 1, got %d", p.Limit) }
	if q := strings.TrimSpace(p.Query); q == "" {
		rows, err = r.pool.Query(ctx, searchAllSQL, p.AfterID, p.InStockOnly, p.Limit)
	} else {
		rows, err = r.pool.Query(ctx, searchSQL, containsPattern(q), p.AfterID, p.InStockOnly, p.Limit)
	}
	... // วงวน rows เหมือนบทที่ 3
```

## 6. ชั้น HTTP

```go
limit := 0
if raw := params.Get("limit"); raw != "" {
	v, err := strconv.Atoi(raw)
	if err != nil { /* 400: ต้องเป็นจำนวนเต็ม */ }
	if v < 1      { /* 422 limit */ }   // 0 ต้องไม่แปลว่า "ค่าเริ่มต้น" ถ้าส่งมาเอง
	limit = v
}
after, err := decodeCursor(params.Get("cursor"))   // 400 ถ้าผิดรูป
page, err := h.svc.SearchProducts(ctx, catalog.SearchInput{...})
```

`?limit=0` ที่ client ส่งมาเองต้องถูกปฏิเสธ ไม่ใช่เงียบ ๆ กลายเป็น 20 เพราะ "ไม่ส่ง" กับ "ส่ง 0" คือคนละความหมาย

## 7. ผลที่รันจริง

Server ชั่วคราวแบบ memory store มีสินค้า 5 ชิ้น (`p1`..`p5`; `p2` หมดสต็อก):

```
page 1: ['p1', 'p2'] cDI
page 2: ['p3', 'p4'] cDQ
page 3: ['p5']       None           ← next_cursor เป็น null

in_stock=true&limit=2: ['p1', 'p3'] cDM       ← ข้าม p2 แล้วหน้ายังเต็ม

?limit=0    → 422 {"errors":[{"field":"limit","message":"must be between 1 and 100"}], ...}
?limit=abc  → 400 query parameter "limit" must be an integer
?cursor=!!! → 400 query parameter "cursor" is not valid: use the next_cursor value of a previous response
```

เดินทุกหน้าด้วยตัวเอง (บนเครื่องคุณ):

```bash
curl -s 'localhost:8080/products?limit=2'                  # จด next_cursor
curl -s 'localhost:8080/products?limit=2&cursor=cDI'       # แทน cDI ด้วยค่าที่ได้
```

## 8. Common Mistakes

| ความผิดพลาด | ผลที่เกิด | วิธีที่ถูก |
|---|---|---|
| กรองหลัง `LIMIT` (หรือใน Service หลังดึงหน้า) | หน้าสั้นหรือว่างทั้งที่ยังมีข้อมูล | กรองใน SQL ก่อน `LIMIT` |
| ใช้ OFFSET กับตารางโตเรื่อย ๆ | ยิ่งลึกยิ่งช้า, ข้อมูลซ้ำ/ตกหล่นเมื่อมีการแทรก | keyset |
| keyset แต่เรียงด้วยคอลัมน์ที่ซ้ำได้ | แถวที่ค่าเท่ากันตกหล่น | เพิ่ม `id` เป็นตัวตัดสิน |
| `LIMIT` = 0 หมายถึงไม่จำกัด | วันหนึ่งคืนทั้งตาราง | ถือเป็น error |
| ไม่มีค่าสูงสุดของ `limit` | `limit=1000000` ได้ทั้งตาราง | `MaxPageSize` |
| `COUNT(*)` ทุกครั้งเพื่อรู้ว่ามีหน้าถัดไป | ช้าบนตารางใหญ่ | ขอเกินหนึ่งแถว |
| ลืมวงเล็บรอบ `OR` ใน WHERE | ตัวกรองใช้ผิดกลุ่มเงื่อนไข | วงเล็บ + test ที่ครอบ |
| ให้ client ประกอบ cursor เอง | แก้รูปแบบแล้ว client พัง | opaque, ส่งกลับตามที่ได้ |
| เชื่อว่า base64 = ปลอดภัย | ข้อมูลใน cursor ถูกแก้ | ถ้าต้องกันการแก้ให้เซ็นลายเซ็น |
| แก้ Repository แล้วแก้แค่ Memory | Postgres คอมไพล์ไม่ผ่านหรือพฤติกรรมต่าง | contract suite รันกับทุก implementation |
| แก้โค้ดแล้วไม่แก้ `openapi.yaml` | สเปกโกหก | แก้คู่กัน |

## 9. Security Considerations

- **ปิดช่อง DoS ที่ค้างจากบทที่ 3:** ผลลัพธ์ต่อคำขอ ≤ 100 แถว ทว่ายังไม่มี rate limit และยัง **ไม่มี auth** (ดู Known Issues) ผู้โจมตียังเรียกถี่ ๆ ได้
- **cursor เป็นข้อมูลจากผู้ใช้** ถูกส่งเป็นพารามิเตอร์ `$n` เสมอ ไม่ต่อเป็น SQL ค่าอะไรก็ถูกค้นเป็นข้อความ ไม่มี injection (Exercise: จำกัดความยาว)
- **ไม่รั่ว ID ภายใน:** ID เป็นสตริงสุ่มอยู่แล้ว (บทที่ 4) ถ้าใช้เลขเรียงลำดับ cursor จะเปิดเผยจำนวนข้อมูลและให้เดาข้างเคียงได้
- **ผลลัพธ์ทางสถิติ:** ไม่มียอดรวมโดยเจตนา (กัน `COUNT(*)` และไม่เปิดเผยขนาดแค็ตตาล็อกให้คู่แข่ง) แต่ client ยังนับเองได้ถ้าเดินทุกหน้า

## 10. Exercise — จำกัดความยาว cursor

**โจทย์:** cursor ที่ decode แล้วยาวเกิน 64 ไบต์ต้องได้ 400 (ID ของเรายาว 34 ไบต์) เพื่อกัน client ยัดข้อมูลมหาศาลเข้ามาในพารามิเตอร์

1. เขียน test ที่ `encodeCursor` สตริง 64 ตัว (ต้องผ่าน) และ 65 ตัว (ต้อง error) ยืนยันว่ากรณี 65 ล้ม
2. แก้ `decodeCursor` ให้ผ่าน

**ผลที่ควรได้:** `go test -race ./internal/httpapi` ผ่าน

<details><summary>เฉลย (รันจริงในสำเนาแยก)</summary>

```go
const maxCursorBytes = 64

b, err := base64.RawURLEncoding.DecodeString(cursor)
if err != nil || len(b) == 0 || len(b) > maxCursorBytes {
	return "", errBadCursor
}
```

test: `decodeCursor(encodeCursor(strings.Repeat("a", 64)))` ไม่มี error; ที่ 65 ได้ `errBadCursor` ผลที่รัน: ผ่าน

(ข้อสังเกต: ในทางปฏิบัติ server ก็จำกัดขนาดบรรทัด request/header อยู่แล้ว เฉลยนี้เป็นการป้องกันหลายชั้น และใส่ใน `api/` แล้วตามคำขอผู้เรียน (8 ธ.ค. 2026))
</details>

## 11. Knowledge Check

**1. ผู้ใช้เปิดหน้า 1 (20 รายการ) แล้วมีสินค้าใหม่ถูกแทรกเข้ามา `id` น้อยกว่ารายการทั้งหมดบนหน้า 1 จากนั้นกด "หน้าถัดไป" OFFSET กับ keyset ให้ผลต่างกันอย่างไร**
<details><summary>เฉลย</summary>OFFSET (<code>OFFSET 20</code>) เห็นแถวทุกแถวเลื่อนลงหนึ่งตำแหน่ง รายการสุดท้ายของหน้า 1 กลับมาซ้ำเป็นรายการแรกของหน้า 2 Keyset (<code>id > $last</code>) ไม่ได้รับผลกระทบ (test <code>a product inserted before the cursor does not shift the next page</code>)</details>

**2. ทำไมกรอง `in_stock` ใน Service หลังได้ผลลัพธ์จาก `LIMIT 20` จึงผิด**
<details><summary>เฉลย</summary>แถวที่ถูกกรองทิ้งทำให้หน้าสั้นกว่าที่ขอ และถ้า 20 แถวนั้นหมดสต็อกทั้งหมด จะได้หน้าว่างทั้งที่ยังมีสินค้าตรงเงื่อนไขในหน้าถัดไป ต้องกรองในฐานข้อมูลก่อน <code>LIMIT</code></details>

**3. Service ขอ `limit + 1` แถวทำไม**
<details><summary>เฉลย</summary>เพื่อรู้ว่ามีหน้าถัดไปไหมโดยไม่ต้อง <code>COUNT(*)</code> ถ้าได้แถวที่ limit+1 กลับมา แปลว่ามีต่อ แล้วตัดแถวเกินทิ้ง และไม่ทำให้ client ได้ cursor ไปเจอหน้าว่างเมื่อหน้าสุดท้ายเต็มพอดี</details>

**4. `?limit=0` ควรเป็นอะไร และทำไมไม่ปล่อยให้เป็นค่าเริ่มต้น**
<details><summary>เฉลย</summary>422 ที่ฟิลด์ <code>limit</code> เพราะ "ไม่ส่ง" กับ "ส่ง 0" ต่างกัน การเงียบ ๆ แปลง 0 เป็น 20 ซ่อนบั๊กฝั่ง client</details>

**5. ถูกหรือผิด: cursor แบบ base64 ป้องกันไม่ให้ client แก้ตำแหน่งที่จะอ่านต่อ**
<details><summary>เฉลย</summary>ผิด base64 เป็นแค่การห่อข้อมูล ใครก็ decode แล้วแก้ได้ ในกรณีนี้ไม่เป็นไร เพราะตำแหน่งที่ client ระบุเองก็ขอได้อยู่แล้ว แต่ถ้าใน cursor มีข้อมูลที่ต้องกันการแก้ ต้องเซ็นลายเซ็น</details>

**6. ถ้าอยากเรียงตามราคาแล้วทำ keyset ได้ไหม**
<details><summary>เฉลย</summary>ได้ แต่ราคาซ้ำกันได้จึงต้องใช้คู่ <code>(price, id)</code> ทั้งในการเรียงและเงื่อนไข <code>WHERE (price, id) > ($p, $i)</code> และ cursor ต้องเก็บทั้งสองค่า (ผมไม่ได้ทำหรือทดสอบแบบนี้ในบทนี้)</details>

## 12. References

| แหล่ง | ใช้ยืนยันอะไร | สถานะ |
|---|---|---|
| PostgreSQL 16.15 ที่รันเอง | พฤติกรรม SQL ทั้งหมด, `EXPLAIN` ในหัวข้อ 2 | ✅ รันจริง 2026-12-08 |
| เอกสาร PostgreSQL เรื่อง `LIMIT/OFFSET` และ row-wise comparison | ข้อกำหนดของ keyset หลายคอลัมน์ | **ยังไม่ได้เปิดอ่านใน session นี้** |
| เอกสาร pgx เรื่องการส่งอาร์กิวเมนต์ `int` | ชนิดของ `LIMIT $n` | **ยังไม่ได้ยืนยัน** |
| สเปก OpenAPI 3.1 | `type: [string, "null"]` สำหรับ `next_cursor` | **ยังไม่ได้เปิดอ่านและยังไม่ผ่านตัวตรวจ** (รูปแบบ array ของ type เป็นของ 3.1 ตามที่ผมรู้) |

---

**บทถัดไป:** บทที่ 6 — ปิดสัปดาห์ที่ 1: ต่อ Postgres เข้ากับ `cmd/api` ให้ครบวงจรเมื่อ checklist บทที่ 3 ผ่านบนเครื่องคุณ, ทบทวนตาม Checkpoint W1 ใน ROADMAP (`go test ./...` ผ่าน และอธิบายได้ว่า interface ของ Go ต่างจาก C# อย่างไร) แล้วเริ่มเตรียม W2 (React) ถ้า checklist ยังไม่ผ่าน บทนั้นจะเป็นการแก้ปัญหาที่เจอก่อน
