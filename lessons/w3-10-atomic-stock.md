---
id: w3-10-atomic-stock
phase: backend
week: 3
title: "ตัดสต็อกแบบ atomic: สองคนซื้อชิ้นสุดท้ายพร้อมกัน"
tier: must
estimated_hours: 3
prerequisites: [w1-03-postgresql-pgx]
capstone_milestone: M3
outcome: "ReserveStock ไม่ขายเกินแม้เรียกพร้อมกัน ทั้ง memory และ PostgreSQL พร้อม contract test"
tested_with: "Go 1.27.4 (windows) · Go 1.25 (docker, -race) · PostgreSQL 16 · pgx 5.13.0"
last_verified: 2026-12-08
---

# บทที่ 10 — ตัดสต็อกแบบ atomic

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| จำลองบั๊กเดิมกับ PostgreSQL (3 รอบ) | ✅ สต็อก 5 แต่ขายสำเร็จ 20 ครั้ง |
| `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...` | ✅ |
| integration test ของ postgres `-count=10` | ✅ |
| `-race -count=3` ใน docker พร้อมฐานข้อมูลทดสอบ | ✅ |
| เฉลย Exercise | ✅ ใส่ใน `api/` แล้วตามคำขอผู้เรียน (integration `-count=10`, `-race -count=3`) |
| เฉลย Exercise: กรณี deadlock | ✅ ถอด sort ออกแล้วได้ `deadlock detected (SQLSTATE 40P01)`; ใส่กลับแล้วผ่าน |
| เปิดผ่าน HTTP | ⏭️ ตั้งใจไม่ทำ เพราะยังไม่มี auth |

## 1. Learning Objectives

1. อธิบาย race condition แบบ check-then-act
2. รู้ว่าทำไม lock ใน Go อย่างเดียวไม่พอเมื่อใช้ฐานข้อมูล
3. เขียน `UPDATE ... WHERE ... RETURNING` ให้ตรวจและตัดในคำสั่งเดียว
4. ใช้ transaction เมื่อหลายแถวต้องสำเร็จพร้อมกัน
5. เขียน test ที่ยิงพร้อมกันด้วย goroutine และ channel

## 2. บั๊ก

โค้ดเดิมของ `Service.ReserveStock`:

```go
p, err := s.repo.Get(ctx, id)   // 1. อ่าน: stock = 1
if p.Stock < qty { ... }        // 2. ตรวจ: พอ
p.Stock -= qty
s.repo.Save(ctx, p)             // 3. เขียน: stock = 0
```

| เวลา | คนที่ 1 | คนที่ 2 |
|---|---|---|
| t1 | อ่านได้ 1 | |
| t2 | | อ่านได้ 1 |
| t3 | เขียน 0 สำเร็จ | |
| t4 | | เขียน 0 สำเร็จ |

ของมีชิ้นเดียว แต่ขายได้สองครั้ง `CHECK (stock >= 0)` ช่วยไม่ได้ เพราะทั้งสองคนเขียนค่า `0` ที่ถูกกฎ

ฝั่ง frontend คุณอาจเคยเจอแบบนี้เมื่อกดปุ่มสองครั้งแล้ว request ซ้อนกัน แต่ฝั่ง server แต่ละ request เป็น goroutine ของตัวเองและทำงานพร้อมกันจริง

## 3. หลักการแก้

**การตรวจและการเปลี่ยนค่าต้องเป็นขั้นเดียว** และต้องอยู่ที่ที่เก็บข้อมูล จึงย้ายเป็น method ของ `Repository`

```go
ReserveStock(ctx context.Context, id string, qty int) (Product, error)
```

Service เหลือหน้าที่ตรวจ input ([reserve.go](../api/internal/catalog/reserve.go))

## 4. สองการ implement

### 4.1 Memory: lock ครอบทั้งหมด
[memory.go](../api/internal/catalog/memory.go) ใช้ `mu.Lock()` ครอบ อ่าน ตรวจ และเขียน

### 4.2 PostgreSQL: คำสั่งเดียว
[repository.go](../api/internal/postgres/repository.go):

```sql
UPDATE products
SET stock = stock - $2::bigint, updated_at = now()
WHERE id = $1 AND stock >= $2::bigint
RETURNING id, name, description, price_satang, stock
```

- `UPDATE` ล็อกแถว คนที่สองต้องรอจนคนแรกเสร็จ
- จากนั้น PostgreSQL ตรวจ `WHERE` ซ้ำกับค่า**ใหม่** (ระดับ READ COMMITTED ซึ่งเป็นค่าเริ่มต้น)
- ถ้าไม่พอ จะไม่มีแถวถูกแก้ แล้วเราค่อย `Get` เพื่อบอกว่าไม่มีสินค้าหรือของไม่พอ

**ทำไม `sync.Mutex` ใน Go ไม่พอ:** ถ้ารัน API สองเครื่อง แต่ละเครื่องมี mutex ของตัวเอง ที่ร่วมกันมีแค่ฐานข้อมูล

## 5. Test

อยู่ใน [repotest.go](../api/internal/catalog/repotest/repotest.go) ทุก Repository ต้องผ่าน

```go
start := make(chan struct{})
for range buyers {
	go func() {
		<-start                        // รอสัญญาณ
		_, err := repo.ReserveStock(ctx, "p1", 1)
		results <- err                 // ส่งผลกลับ
	}()
}
close(start)                           // ปล่อยทุกตัวพร้อมกัน
```

- `close(channel)` ปลุกทุก goroutine ที่รออยู่
- อ่าน `results` ครบ 20 ครั้ง คือการรอให้ทุกตัวจบ คล้าย `Promise.all`
- ต้องได้สำเร็จ 5 และเหลือ 0

test แบบพร้อมกันที่ผ่าน **ไม่ได้พิสูจน์** ว่าไม่มี race มันแค่ไม่เจอในรอบนั้น หลักประกันจริงมาจากการออกแบบให้เป็นขั้นเดียว

รัน integration test:

```bash
cd api
TEST_DATABASE_URL='postgres://marketplace:dev@127.0.0.1:5433/marketplace_test?sslmode=disable' \
  go test -count=1 ./internal/postgres/
```

## 6. Common Mistakes

| ความผิดพลาด | ผล |
|---|---|
| `SELECT` แล้วค่อย `UPDATE` ใน transaction โดยไม่ใช้ `FOR UPDATE` | ยังขายเกินได้ |
| lock ใน `Get` และ `Save` แยกกัน | ช่องว่างระหว่างสองครั้งยังอยู่ |
| ไม่ตรวจ `qty < 1` | `qty` ติดลบกลายเป็นการเพิ่มสต็อก |
| เรียก `t.Fatal` จาก goroutine อื่น | test ไม่หยุดตามที่คิด |

**ที่ยังไม่แก้:** `Save` เป็น upsert ที่เขียน `stock` ทับ ถ้ามีการแก้สินค้าด้วยข้อมูลเก่าระหว่างที่มีคนซื้อ สต็อกจะผิดได้ ตอนนี้ไม่มี endpoint แก้สินค้า ต้องคิดก่อนเพิ่ม

## 7. Security

ยังไม่มี HTTP endpoint สำหรับตัดสต็อก ถ้าเปิดโดยไม่มี auth ใครก็ทำให้สินค้าหมดได้ และการ retry request จะตัดซ้ำ (ต้องใช้ Idempotency-Key)

## 8. Exercise — ตัดสต็อกหลายรายการ (ทั้งหมดหรือไม่เลย)

**โจทย์:** เพิ่ม `ReserveMany(ctx, []Reservation) error` ใน Repository ทั้งสองตัว ถ้ารายการใดไม่พอ **ห้ามมีรายการใดถูกตัด** นี่คือพื้นฐานของการ checkout ตะกร้า

1. เขียน test ใน `repotest` ก่อน: สินค้า a มี 2, b มี 1 สั่ง a×1 และ b×2 ต้อง error และ a ยังเหลือ 2
2. memory แล้วตามด้วย postgres

**คำใบ้**
- `tx, err := pool.Begin(ctx)` แล้ว `defer tx.Rollback(ctx)`
- ใช้ `tx.QueryRow` ไม่ใช่ `pool.QueryRow`
- ถ้าสองคนล็อก a กับ b สลับลำดับกัน จะ deadlock

<details><summary>เฉลย</summary>

ใน `catalog` (ประกาศใน interface `Repository` ด้วย):

```go
type Reservation struct {
	ID  string
	Qty int
}

func (r *MemoryRepository) ReserveMany(ctx context.Context, items []Reservation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// Work on copies and write back only when every item succeeded.
	changed := map[string]Product{}
	for _, it := range items {
		if it.Qty < 1 {
			return fmt.Errorf("reserve many: qty must be at least 1, got %d", it.Qty)
		}
		p, ok := changed[it.ID]
		if !ok {
			if p, ok = r.products[it.ID]; !ok {
				return ErrNotFound
			}
		}
		if p.Stock < it.Qty {
			return ErrInsufficientStock
		}
		p.Stock -= it.Qty
		changed[it.ID] = p
	}
	for id, p := range changed {
		r.products[id] = p
	}
	return nil
}
```

ใน `postgres` (import `slices` เพิ่ม):

```go
func (r *Repository) ReserveMany(ctx context.Context, items []catalog.Reservation) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return wrapErr(ctx, "begin", err)
	}
	defer tx.Rollback(ctx) // does nothing after a successful Commit

	// Everyone locks rows in the same order, so two carts cannot deadlock.
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b catalog.Reservation) int { return strings.Compare(a.ID, b.ID) })

	for _, it := range sorted {
		if it.Qty < 1 {
			return fmt.Errorf("reserve many: qty must be at least 1, got %d", it.Qty)
		}
		_, err := scanProduct(tx.QueryRow(ctx, reserveSQL, it.ID, it.Qty))
		if errors.Is(err, pgx.ErrNoRows) {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products WHERE id = $1)`, it.ID).Scan(&exists); err != nil {
				return wrapErr(ctx, "reserve many", err)
			}
			if !exists {
				return catalog.ErrNotFound
			}
			return catalog.ErrInsufficientStock
		}
		if err != nil {
			return wrapErr(ctx, "reserve many", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return wrapErr(ctx, "commit", err)
	}
	return nil
}
```
</details>

## 9. Knowledge Check

**1. รัน API สองเครื่อง ใช้ `sync.Mutex` ใน Service กันขายเกินได้ไหม**
<details><summary>เฉลย</summary>ไม่ได้ mutex อยู่ในหน่วยความจำของ process เดียว</details>

**2. `defer tx.Rollback` หลัง `Commit` สำเร็จ ทำให้ข้อมูลหายไหม**
<details><summary>เฉลย</summary>ไม่ transaction จบแล้ว Rollback ไม่มีผล</details>

## 10. References

พฤติกรรม READ COMMITTED มาจากความรู้ของผมและผล test จริง **ไม่ได้เปิดอ่านเอกสารใน session นี้** อ่านต่อที่ https://www.postgresql.org/docs/16/transaction-iso.html
