---
id: w3-13-cart
phase: backend
week: 3
title: "ตะกร้าสินค้า: เจ้าของคนเดียว, PUT ที่ส่งซ้ำได้ และหน้า Cart"
tier: must
estimated_hours: 7
prerequisites: [w3-10-atomic-stock, w3-12-react-login]
capstone_milestone: M2
outcome: "login แล้วเห็นและแก้ตะกร้าของตัวเองได้ และไม่มีทางไปถึงตะกร้าของคนอื่น"
tested_with: "Go 1.27.4 (windows) · golang:1.26 (-race) · PostgreSQL 16 · React 19.3 · Vitest 5.1.2 · Chrome 158 · Edge 158"
last_verified: 2026-12-08
---

# บทที่ 13 — ตะกร้าสินค้า

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| `gofmt`, `go vet`, `golangci-lint`, `go test` | ✅ |
| integration test บน PostgreSQL 16 (`-count=10`) และ `-race -count=3` | ✅ |
| `npm run format:check`, `lint`, `test` (71 กรณี), `build` | ✅ |
| `curl` กับ memory store: 200, 401, 403, 404, 409, 422 | ✅ |
| Chrome 158 และ Edge 158 (headless, Playwright, memory store) ที่ 1280 และ 375 px | ✅ |
| เฉลย Exercise (ทดสอบใน copy นอก repo ทั้ง memory และ PostgreSQL) | ✅ |
| เบราว์เซอร์กับ PostgreSQL store, Firefox, Safari, screen reader | ⏭️ ไม่ได้ตรวจ |

## 1. Learning Objectives

1. ออกแบบ API ที่ "ไปตะกร้าคนอื่นไม่ได้" ตั้งแต่รูปแบบ URL
2. อธิบายว่าทำไม `PUT` (ตั้งค่า) ส่งซ้ำได้ แต่ `POST` (บวกเพิ่ม) ไม่ได้
3. เพิ่มแพ็กเกจใหม่ที่ใช้ `catalog` ผ่าน interface เล็ก ๆ
4. เขียน UI ที่แก้ข้อมูลบน server โดยคำตอบเก่าไม่ทับคำตอบใหม่

## 2. รันก่อน

```bash
cd api && go run ./cmd/api          # memory store ไม่ต้องมีฐานข้อมูล
cd web && npm ci && npm run dev     # อีก terminal หนึ่ง
```

สมัคร, login, เปิดสินค้า, กด "ตั้งจำนวนในตะกร้า" แล้วไปที่ `/cart`

ถ้าใช้ `-store postgres` ต้องรัน `scripts/migrate.sh` ก่อน (migration `0003`)

## 3. Cart คืออะไร และไม่ใช่อะไร

ตะกร้าคือ "ของที่ตั้งใจจะซื้อ" ผู้ใช้หนึ่งคนมีหนึ่งตะกร้า จึงไม่มีตาราง `carts` และไม่มี `cart_id`

- **ไม่จองสต็อก** สองคนใส่ชิ้นสุดท้ายพร้อมกันได้ การตัดจริงเกิดตอน checkout ด้วย `ReserveMany` (บทที่ 10)
- **ไม่เก็บราคา** `Subtotal` และ `Total` คิดจากราคาปัจจุบัน
- ตรวจ `quantity ≤ stock` เพื่อบอกผู้ใช้เร็วเท่านั้น ไม่ใช่การรับประกัน

## 4. ขอบเขตแพ็กเกจ

```
httpapi → cart → catalog
httpapi → auth
```

`cart` ประกาศสิ่งที่ตัวเองต้องการเอง:

```go
type ProductReader interface {
	GetProduct(ctx context.Context, id string) (catalog.Product, error)
}
```

`*catalog.Service` ตรงตาม interface นี้โดยไม่ต้องเขียน `implements` และ `cart` ไม่รู้จัก `auth` เลย
handler ส่ง `u.ID` เข้าไปเป็น `string` ธรรมดา

## 5. PUT ตั้งค่า vs POST บวกเพิ่ม

| คำขอ | ส่งสองครั้ง (เน็ตหลุดแล้ว retry) |
|---|---|
| `POST /cart/items` "เพิ่ม 1" | ได้ 2 ชิ้น ❌ |
| `PUT /cart/items/p1` `{"quantity":1}` | ได้ 1 ชิ้นเท่าเดิม ✅ |
| `DELETE /cart/items/p1` | ครั้งที่สองก็ 200 ✅ |

บทนี้จึงยังไม่ต้องมี Idempotency-Key ส่วน `POST /products` ยังไม่ idempotent และเป็นหัวข้อของบทถัดไป

ปุ่มในหน้าสินค้าเขียนว่า "ตั้งจำนวน" ไม่ใช่ "เพิ่ม" เพราะมันแทนที่จำนวนเดิม

## 6. Migration 0003

ดู `api/migrations/0003_create_cart_items.sql`

- `PRIMARY KEY (user_id, product_id)` — หนึ่งสินค้าหนึ่งแถว และใช้ค้นตะกร้าของผู้ใช้ได้เลย
- ตั้งชื่อ foreign key ทั้งสองตัว เพื่อให้ Go แยกได้ว่า "ไม่มีสินค้า" (404) หรือ "ผู้ใช้ถูกลบ" (500)
- `line_no` แบบ identity เก็บลำดับที่ใส่ `ON CONFLICT DO UPDATE` ไม่เปลี่ยนค่านี้

การเพิ่มหรือแก้คือคำสั่งเดียว:

```sql
INSERT INTO cart_items (user_id, product_id, quantity) VALUES ($1, $2, $3)
ON CONFLICT (user_id, product_id) DO UPDATE SET quantity = EXCLUDED.quantity
```

## 7. Contract suite

`internal/cart/carttest` รันกับทั้ง memory และ PostgreSQL ฐานข้อมูลมี foreign key
factory จึงต้องสร้างผู้ใช้และสินค้าตัวอย่างให้ก่อน

เมื่อมีตารางที่อ้างถึง `products` และ `users` คำสั่ง `TRUNCATE products` เดิมใน test จะล้ม
ต้องระบุ `cart_items` ไปด้วย

## 8. Authorization และ CSRF

ไม่มี user id ใน URL หรือ body เลย เจ้าของมาจาก session เท่านั้น
จึงไม่มีค่าอะไรให้ผู้โจมตีเปลี่ยน (ช่องโหว่แบบนี้เรียกว่า IDOR)

`TestCartsAreSeparate` ใน `httpapi/cart_test.go` คือ checkpoint ของ W3: alice กับ bob เห็นเฉพาะของตัวเอง

`PUT` และ `DELETE` จาก origin อื่นถูก `CrossOriginProtection` ตอบ 403 โดยไม่ต้องเพิ่มโค้ด

## 9. React

เทียบ Vue:

| Vue | React ในบทนี้ |
|---|---|
| composable `useCart()` คืน `ref` | hook `useCart()` คืนค่าและฟังก์ชัน |
| `emit('remove', id)` | ส่ง callback `onRemove` เป็น prop |
| `v-model.number` บน `<select>` | `value` + `onChange` + `Number()` |
| `:key` เพื่อสร้าง component ใหม่ | `key={user.id}` |

สองเรื่องที่ต้องระวัง:

1. **คำตอบสลับลำดับ** ทุกคำขอตอบตะกร้าทั้งใบ ถ้าส่งสองคำขอซ้อนกัน คำตอบเก่าอาจมาทีหลังและทับของใหม่
   `useCart` จึงให้แก้ได้ทีละคำขอ และปิดปุ่มทุกปุ่มระหว่างรอ
   ใช้ `useRef` เพิ่มจาก `pending` เพราะ state เปลี่ยนบนจอใน render ถัดไป แต่ ref เปลี่ยนทันที
2. **เปลี่ยนผู้ใช้** `<CartView key={state.user.id} />` ทิ้งตะกร้าเก่าทั้งหมด คนถัดไปบนเครื่องเดียวกันจะไม่เห็นแวบหนึ่ง

## 10. Test

```bash
cd api && go test -count=1 ./internal/cart/ ./internal/httpapi/
cd web && npm test
```

## 11. Common Mistakes

1. ทำ "เพิ่มจำนวน" ด้วยอ่านค่าแล้วเขียนกลับ (สองคำสั่ง) → lost update ถ้าต้องบวกจริง ให้บวกในคำสั่ง SQL เดียว
2. `SELECT` ก่อนแล้วค่อย `INSERT` → สองคำขอแรกพร้อมกันชน primary key ใช้ `ON CONFLICT`
3. คิดว่าการตรวจสต็อกในตะกร้าปลอดภัยแล้ว มันคือ check-then-act ที่ยอมรับได้เพราะยังไม่ได้ขาย
4. memory repository คืน slice ภายในออกไปตรง ๆ → ผู้เรียกแก้ข้อมูลได้โดยไม่ผ่าน lock
5. ปิดปุ่มเฉพาะแถวที่กด → แถวอื่นยังส่งซ้อนได้

## 12. ข้อจำกัดที่ยังเหลือ

- การจำกัด 20 รายการมาจาก Exercise (โค้ดใน repo ใส่เฉลยแล้ว ตามคำขอผู้เรียน)
- `GET /cart` อ่านสินค้าทีละรายการ (N+1) และแต่ละรายการอาจอ่านคนละเวลา
- แท็บอื่นไม่รู้ว่าตะกร้าเปลี่ยนจนกว่าจะโหลดใหม่
- ยังไม่มี rate limit

## 13. Exercise — ตะกร้ามีได้ไม่เกิน 20 รายการ แม้ส่งพร้อมกัน

โจทย์:

- ใส่สินค้าใหม่ตอนมี 20 รายการแล้ว → `409` `"cart is full"`
- แก้จำนวนของรายการเดิมในตะกร้าที่เต็มต้องยังได้
- เขียน test ใน `carttest` ก่อน: 30 goroutine ใส่สินค้าคนละตัว ต้องเหลือ 20 รายการพอดี
- ประกาศ `cart.MaxLines` และ `cart.ErrCartFull` เอง `SetItem` คืน error นี้ (signature ไม่เปลี่ยน)
  **กฎต้องอยู่ใน Repository** ถ้า Service นับเองแล้วค่อยเขียน จะแข่งกันได้
- แสดงข้อความภาษาไทยบนเว็บเมื่อ `detail` เป็น `cart is full` (ดู `web/src/cart/cartMessage.ts`) และเพิ่มคำอธิบายใน `openapi.yaml`

คำใบ้: transaction แบบบทที่ 10 และ `SELECT ... FOR NO KEY UPDATE` บนแถวของผู้ใช้

<details>
<summary>เฉลย (ลองเองก่อน)</summary>

`cart/repository.go`:

```go
// MaxLines is the most different products one cart may hold.
const MaxLines = 20

// ErrCartFull means a new line would exceed MaxLines.
var ErrCartFull = errors.New("cart is full")
```

`cart/memory.go` ใน `SetItem` หลังได้ lock และ `i` แล้ว:

```go
if i < 0 && len(r.carts[userID]) >= MaxLines {
	return ErrCartFull
}
```

`postgres/cart.go`:

```go
const (
	lockCartOwnerSQL   = `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`
	countOtherLinesSQL = `SELECT count(*) FROM cart_items WHERE user_id = $1 AND product_id <> $2`
)

// ใน SetItem
tx, err := r.pool.Begin(ctx)
if err != nil {
	return wrapErr(ctx, "begin cart change", err)
}
defer func() { _ = tx.Rollback(ctx) }()
if _, err := tx.Exec(ctx, lockCartOwnerSQL, userID); err != nil {
	return wrapErr(ctx, "lock cart", err)
}
var others int
if err := tx.QueryRow(ctx, countOtherLinesSQL, userID, item.ProductID).Scan(&others); err != nil {
	return wrapErr(ctx, "count cart lines", err)
}
if others >= cart.MaxLines {
	return cart.ErrCartFull
}
// INSERT ... ON CONFLICT เดิม แต่เรียกผ่าน tx, ตรวจ error เหมือนเดิม แล้ว tx.Commit(ctx)
```

ทำไมต้อง lock: ภายใต้ READ COMMITTED สอง transaction นับได้ 19 พร้อมกัน แล้วต่างคนต่างใส่ → 21
การ lock แถวผู้ใช้ทำให้ตะกร้าเดียวกันเข้าคิว ส่วนคนอื่นไม่ถูกบล็อก
`FOR NO KEY UPDATE` ไม่ขวางแถวใหม่ที่อ้างถึงผู้ใช้ เช่น session

`httpapi/httpx/errors.go` ใน `Responder.Error`:

```go
case errors.Is(err, cart.ErrCartFull):
	WriteProblem(w, r, http.StatusConflict, "cart is full", nil)
```

`web/src/cart/cartMessage.ts`:

```ts
if (err.status === 409 && err.message === "cart is full") return "ตะกร้าเต็มแล้ว (สูงสุด 20 รายการ)";
```

</details>

## 14. Knowledge Check

1. ทำไม `DELETE` สินค้าที่ไม่อยู่ในตะกร้าจึงตอบ 200 ไม่ใช่ 404
2. ถ้าเพิ่ม `GET /users/{id}/cart` จะต้องตรวจอะไรเพิ่ม
3. สต็อกเหลือ 1 แต่สองคนใส่ตะกร้าได้ทั้งคู่ เป็นบั๊กหรือไม่ แล้วจุดไหนต้องกัน
4. ถ้าเอา `busy` ref ออก เหลือแค่ `disabled={pending}` จะเกิดอะไรได้

## 15. แหล่งอ้างอิง

ไม่ได้เปิดตรวจใน session นี้:

- RFC 9110 §9.2.2 Idempotent Methods
- PostgreSQL: Explicit Locking (row-level locks), INSERT ... ON CONFLICT
- OWASP: Insecure Direct Object Reference
