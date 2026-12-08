---
id: w3-14-idempotency-key
phase: backend
week: 3
title: "Idempotency-Key: ส่ง POST ซ้ำได้โดยไม่ได้ของซ้ำ"
tier: must
estimated_hours: 2
prerequisites: [w3-10-atomic-stock, w3-11-session-login, w3-13-cart]
capstone_milestone: M3
outcome: "ส่ง POST /products ซ้ำด้วย key เดิมแล้วได้สินค้าชิ้นเดียวและคำตอบเดิม"
tested_with: "Go 1.27.4 (windows) · golang:1.26 (-race) · PostgreSQL 16"
last_verified: 2026-12-09
---

# บทที่ 14 — Idempotency-Key

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| `gofmt`, `go vet`, `golangci-lint`, `go test` | ✅ |
| integration test บน PostgreSQL 16 (`-count=10`) และ `-race -count=3` | ✅ |
| `curl` กับ memory store: 201, 201 ซ้ำ, 422, 400 | ✅ |
| Exercise (ใส่ใน `api/` แล้วตามคำขอผู้เรียน): `gofmt`, `vet`, lint, `test`, integration, `-race` | ✅ |
| `curl` หรือเบราว์เซอร์กับ PostgreSQL store, Swagger UI | ⏭️ ไม่ได้ตรวจ |

## 1. Learning Objectives

- อธิบายได้ว่าทำไม client ถึง "ไม่รู้" ว่า POST สำเร็จหรือไม่
- ใช้ unique index เป็น lock ระหว่างคำขอที่ซ้อนกัน
- ทำให้สองการเขียนสำเร็จหรือล้มพร้อมกันด้วย transaction

## 2. ปัญหา

client ส่ง `POST /products` แล้วเน็ตหลุดก่อนได้คำตอบ server อาจยังไม่ได้ทำ หรือทำเสร็จแล้ว client แยกสองกรณีนี้ไม่ได้ ถ้าส่งซ้ำอาจได้สินค้าสองชิ้น ถ้าไม่ส่งซ้ำอาจไม่ได้เลย

บทที่ 13 แก้ปัญหานี้ด้วย `PUT` ที่ "ตั้งค่า" (ส่งกี่ครั้งผลเท่าเดิม) แต่การสร้างสินค้าใช้ `POST` เพราะ server เป็นผู้ออก ID จึงต้องให้ client บอกว่า "นี่คือคำขอเดิม" ด้วย `Idempotency-Key`

เทียบกับ Vue: การปิดปุ่ม submit ระหว่างรอช่วยกันดับเบิลคลิก แต่กัน retry จากเน็ตหลุด, reload หรือ agent ที่เรียกซ้ำไม่ได้ กฎต้องอยู่ที่ server

## 3. รันก่อน

ใน `api/` เปิด server (memory store) ด้วย `go run ./cmd/api -addr 127.0.0.1:8081` แล้วรันใน Git Bash อีกหน้าต่าง:

```bash
u=http://127.0.0.1:8081
c='{"email":"a@example.com","password":"correct horse battery staple"}'
j='Content-Type: application/json'
curl -s -H "$j" -d "$c" $u/users
curl -s -c jar.txt -H "$j" -d "$c" $u/sessions

# รันบรรทัดนี้สองครั้ง แล้วเทียบ id
curl -i -b jar.txt -H "$j" -H 'Idempotency-Key: demo-1' \
  -d '{"name":"Keyboard","price_satang":100}' $u/products
```

ลองต่อ: เปลี่ยน `name` โดยใช้ key เดิม (ได้ 422) และส่งสองครั้งโดยไม่มี header (ได้สินค้าสองชิ้น) เสร็จแล้วลบ `jar.txt` เพราะมี session token

ถ้าใช้ `-store postgres` กับฐานข้อมูลเดิม ต้องรัน `scripts/migrate.sh` ก่อน (migration 0004)

## 4. กฎของ API

| กรณี | คำตอบ |
|---|---|
| ไม่ส่ง header | สร้างใหม่ทุกครั้ง (เหมือนเดิม) |
| key ใหม่ | 201 |
| key เดิม ค่าเดิม | 201, body และ `Location` เดิม |
| key เดิม ค่าต่าง | 422 |
| คำขอซ้อนกัน | คำขอหลังรอ แล้วได้ 201 เดียวกัน รอเกิน timeout ได้ 503 |
| key ว่าง, ยาวเกิน 255, มีช่องว่างหรืออักขระที่ไม่ใช่ ASCII, ส่งสอง header | 400 |

- **ขอบเขตคือ ผู้ใช้ + key** ถ้าใช้ key อย่างเดียว ผู้ใช้อื่นที่เดา key ได้จะเห็นผลของเรา
- **อายุ 24 ชม.** นับตามนาฬิกาของ API
- **เก็บเฉพาะความสำเร็จ** คำขอที่ไม่ได้ commit ไม่จอง key จึงส่งซ้ำได้ ข้อควรรู้: ถ้า timeout ตอน `COMMIT` อาจได้ 503 ทั้งที่บันทึกแล้ว การส่งซ้ำจะได้ผลเดิม
- **คำตอบเดิม** คือสินค้า "ตอนสร้าง" แม้ stock จะเปลี่ยนไปแล้ว

หมายเหตุ: มีร่างมาตรฐานของ IETF เรื่อง header นี้ ซึ่งเท่าที่ทราบตอบ 409 เมื่อคำขอซ้อนกัน และกำหนดให้ค่าเป็น string ในเครื่องหมายคำพูด โปรเจกต์นี้เลือกให้รอ และรับค่าแบบไม่มีเครื่องหมายคำพูด (ยังไม่ได้เปิดร่างตรวจในบทนี้)

## 5. Fingerprint: "คำขอเดิม" หมายถึงอะไร

`catalog/idempotency.go` hash ค่า **หลัง trim** ของ name, description, price, stock ด้วย SHA-256 ไม่ได้ hash body ดิบ ดังนั้น `{"name":" x ","price_satang":1}` กับ `{"price_satang":1,"name":"x","stock":0}` ถือเป็นคำขอเดียวกัน

ถ้าไม่เทียบ แล้ว client ใช้ key ซ้ำกับสินค้าคนละชิ้น server จะตอบ 201 ของชิ้นเก่า client จะเข้าใจว่าชิ้นใหม่ถูกสร้างแล้ว

## 6. หัวใจของบท: สองอย่างในขั้นเดียว

แบบที่ผิด:

```text
1. มี key นี้ไหม?      ← สองคำขอตอบว่า "ไม่มี" พร้อมกันได้
2. บันทึกสินค้า        ← ถ้า process ตายตรงนี้ จะมีสินค้าแต่ไม่มี key
3. บันทึก key
```

จึงเพิ่ม method เดียวใน Repository คือ `CreateOnce` (เหตุผลเดียวกับ `ReserveStock` ในบทที่ 10)

- **memory:** `sync.RWMutex` (ใช้ `Lock` ฝั่งเขียน) ครอบทั้งการอ่านและการเขียน
- **PostgreSQL:** transaction เดียว (`postgres/idempotency.go`)
  1. `INSERT ... ON CONFLICT (user_id, key) DO UPDATE ... WHERE expires_at <= now` เพื่อจอง key
  2. ได้ 1 แถว → บันทึกสินค้า → `COMMIT`
  3. ได้ 0 แถว → key ยังไม่หมดอายุ → อ่านผลเดิม

เมื่อคำขอ A insert key แล้วแต่ยังไม่ commit คำขอ B ที่ insert key เดียวกันจะ **ค้างรอที่ unique index** ถ้า A commit B เห็นแถว แล้วได้ผลเดิม (หรือ 422 ถ้าค่าต่างกัน) ถ้า A rollback B insert ได้เอง ส่วนกรณี key หมดอายุ แถวมีอยู่แล้ว B จะรอ lock ของแถวนั้นแทน จึงไม่ต้องเก็บสถานะ "กำลังทำ" และไม่มีสถานะค้างให้กู้

## 7. Migration 0004

ตาราง `idempotency_keys` มี primary key `(user_id, key)` และเก็บ **สำเนา** ของสินค้า ไม่ใช่ foreign key ไป `products` เพราะคำตอบซ้ำต้องเหมือนเดิมแม้สินค้าเปลี่ยนไป

## 8. ขอบเขตแพ็กเกจ

| แพ็กเกจ | งาน |
|---|---|
| `catalog` | กฎของ key, fingerprint, อายุ; รับเจ้าของเป็น string จึงไม่รู้จัก `auth` |
| `postgres` | SQL และ transaction |
| `httpapi/products` | อ่าน header; รับฟังก์ชัน `userID` เข้ามา จึงไม่ import `accounts` |
| `httpapi/httpx` | แปลง error เป็น 400 และ 422 |

MCP ในอนาคตเรียก `Service.AddProductOnce` ได้เลยโดยได้กฎชุดเดียวกัน

## 9. Test

- `catalog/repotest/idempotency.go`: ทั้งสอง store ต้องผ่าน รวมการยิง 20 goroutine พร้อมกัน ทั้งกับ key ใหม่และ key ที่หมดอายุ
- `postgres`: `TestFailedCreateOnceKeepsNoKey` ทำให้การบันทึกสินค้าล้มหลังจอง key แล้วส่งซ้ำได้
- `httpapi/idempotency_test.go` และ `contract_test.go`: พฤติกรรมระดับ HTTP

## 10. Common Mistakes

- เช็ค key ด้วย `SELECT` แล้วค่อย `INSERT` (race)
- บันทึก key ด้วย `r.pool` แทน `tx` ทำให้ commit แยกกัน
- เก็บ error 500 ไว้เป็นคำตอบของ key ทำให้ retry ไม่มีทางสำเร็จ
- client สร้าง key ใหม่ทุกครั้งที่ retry (key ต้องสร้างครั้งเดียวต่อ "ความตั้งใจ" หนึ่งครั้ง)

## 11. ข้อจำกัดที่ยังเหลือ

- แถวในตารางและ record ใน memory store ที่หมดอายุไม่ถูกลบ (จะถูกเขียนทับเมื่อใช้ key เดิมเท่านั้น)
- ไม่จำกัดจำนวน key ต่อผู้ใช้
- header ไม่บังคับ client ที่ไม่ส่งยังสร้างของซ้ำได้

## 12. Exercise — บอก client ว่านี่คือคำตอบซ้ำ

**โจทย์:** เมื่อ `POST /products` ตอบผลที่สร้างไว้ก่อนแล้ว ให้ใส่ header `Idempotent-Replayed: true` ครั้งแรกและคำขอที่ไม่มี key ต้องไม่มี header นี้

**เกณฑ์ผ่าน**
1. test ใน `httpapi` ตรวจทั้งครั้งแรกและครั้งซ้ำ
2. `openapi.yaml` บอก header นี้ใต้ response 201
3. `httpapi` ไม่ถือกฎเอง: ชั้น `catalog` เป็นผู้บอกว่าซ้ำหรือไม่
4. `go test ./...` ผ่าน

**คำใบ้:** ลองคิดว่า Service รู้อะไรอยู่แล้วก่อนเรียก `CreateOnce` อาจไม่ต้องแก้ Repository

## 13. Knowledge Check

1. ทำไมต้องจอง key **ก่อน** บันทึกสินค้า?
2. ถ้า `COMMIT` สำเร็จแต่คำตอบไปไม่ถึง client การส่งซ้ำได้อะไร?
3. ถ้าลบ `user_id` ออกจาก primary key จะเกิดปัญหาความปลอดภัยอะไร?
4. ทำไม hash หลัง trim ไม่ใช่ body ดิบ?

## 14. เฉลย

### Exercise

Service รู้ ID ที่เพิ่งสุ่มให้คำขอนี้อยู่แล้ว (`p.ID`) ถ้า `CreateOnce` คืน ID อื่น แปลว่าเป็นผลของคำขอก่อนหน้า

```go
return stored, stored.ID != p.ID, nil
```

- Repository ทั้งสองตัวและ contract suite ไม่ต้องแก้
- `catalog` เป็นผู้ตัดสินว่าซ้ำหรือไม่ handler แค่แปลง `bool` เป็น header
- วิธีนี้อาศัยว่า ID สุ่ม 128 บิตไม่ชนกัน ถ้าวันหนึ่ง client เลือก ID เองได้ วิธีนี้จะใช้ไม่ได้

### Knowledge Check

1. **ทำไมจอง key ก่อนบันทึกสินค้า?** แถว key คือ lock คำขอซ้อนกันจะค้างที่ unique index ก่อนทำงานอื่น และรู้ทันทีว่าต้อง replay ถ้าบันทึกสินค้าก่อน คำขอหลังจะ insert สินค้าแล้วต้อง rollback ทิ้ง ถ้าอยู่ใน transaction เดียวกันผลยังถูก แต่เสียงานเปล่า และใน path ของ replay ต้องไม่ `COMMIT`
2. **`COMMIT` สำเร็จแต่คำตอบหาย ส่งซ้ำได้อะไร?** 201, body และ `Location` เดิม พร้อม `Idempotent-Replayed: true` ไม่มีสินค้าชิ้นที่สอง (ภายใน 24 ชม.)
3. **ถ้าลบ `user_id` ออกจาก primary key?** ผู้ใช้ทุกคนใช้ key ชุดเดียวกัน คนที่ส่ง key และค่าตรงกับของคนอื่นจะได้สินค้าของคนนั้น (ข้อมูลรั่ว) คนที่ส่ง key เดียวกันแต่ค่าต่างจะได้ 422 (รู้ว่า key ถูกใช้ และขัดขวางคนอื่นได้ด้วยการจอง key ก่อน)
4. **ทำไม hash หลัง trim?** สิ่งที่ต้องเทียบคือ "ความตั้งใจ" ไม่ใช่ตัวอักษร JSON ที่ลำดับ field หรือช่องว่างต่างกันให้สินค้าเดียวกัน ถ้า hash body ดิบ retry ที่ถูกต้องอาจโดน 422

## 15. แหล่งอ้างอิง

- PostgreSQL: [INSERT ... ON CONFLICT](https://www.postgresql.org/docs/16/sql-insert.html), [Read Committed](https://www.postgresql.org/docs/16/transaction-iso.html)
- IETF: [The Idempotency-Key HTTP Header Field (draft)](https://datatracker.ietf.org/doc/draft-ietf-httpapi-idempotency-key-header/)
