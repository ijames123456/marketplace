---
id: w1-06-week1-wrapup
phase: go-backend
week: 1
title: "ปิดสัปดาห์ที่ 1: ตรวจโค้ดตัวเอง, interface ของ Go เทียบ C#, และสคริปต์ยืนยันทั้งระบบ"
tier: must
estimated_hours: 3
prerequisites: [w1-01-go-fundamentals, w1-02-context-and-http, w1-03-postgresql-pgx, w1-04-post-products-validation-openapi, w1-05-pagination]
capstone_milestone: M1
outcome: "scripts/verify.sh รันหนึ่งคำสั่งแล้วบอกชัดว่าอะไรผ่าน/ไม่ผ่าน/ยังไม่ได้ตรวจ; อธิบาย interface ของ Go เทียบ C# ได้; และรู้รายการช่องว่างที่ยังเปิดอยู่ก่อนเข้า W2"
tested_with: "go1.24.7 · ไม่มีส่วนที่พึ่ง pgx หรือ Postgres ในบทนี้ ยกเว้นสคริปต์ verify.sh ที่มีกิ่งตรวจฐานข้อมูล (ดูกล่องสถานะ)"
last_verified: 2026-12-08
---

# บทที่ 6 — ปิดสัปดาห์ที่ 1

บทนี้ไม่เพิ่มฟีเจอร์ แต่ทำสามอย่างที่ Checkpoint W1 ใน ROADMAP ต้องการ: ตรวจว่า `go test ./...` ผ่านจริง, อธิบายได้ว่า interface ของ Go ต่างจาก C# อย่างไร, และรู้ว่าอะไรยัง **ไม่ได้ตรวจ** ก่อนก้าวต่อ

## สถานะการทดสอบ

| ส่วน | สถานะ | หลักฐาน |
|---|---|---|
| บั๊กที่พบในการตรวจโค้ด (หัวข้อ 2) | ✅ | test ล้มก่อนแก้ (แสดงผลจริง) แล้วผ่านหลังแก้ |
| `catalog` + `httpapi`: `go vet`, `go test -race` | ✅ | ผ่าน; coverage 83.2% และ 93.3% (ที่วัดก่อนแก้บั๊กนี้; ตัวเลขเป็นแค่ "บรรทัดที่ถูกรัน" ไม่ได้บอกว่า test ดี) |
| โปรแกรมสาธิต typed-nil (หัวข้อ 3) | ✅ | รันจริง ผลที่แสดงคือ output ที่จับมา |
| `scripts/verify.sh` กิ่ง "ไม่มี pgx" | ✅ | รันจริง: ผ่านทั้งสามขั้นและบอก SKIP ฐานข้อมูล; จงใจทำให้ `gofmt` ล้มแล้วได้ `RESULT: FAILED` exit 1; ลบไฟล์ที่ทำพังแล้วกลับเป็น exit 0 |
| `scripts/verify.sh` กิ่ง "มี pgx + ฐานข้อมูล" | ⚠️ **ยังไม่เคยรัน** | ต้องมี pgx จริงและ Postgres; ตรรกะอ่านแล้ว แต่ไม่ได้ทดสอบ |
| `internal/postgres`, `cmd/api` | ⚠️ | ยัง build ไม่ผ่านจนกว่า `go get` pgx (sandbox ของผมเข้า proxy.golang.org ไม่ได้ ตรวจซ้ำแล้ววันนี้: ยังเป็นเหมือนเดิม) |
| **Checklist บทที่ 3 (หัวข้อ 5.7)** | ⚠️ **ผมยังไม่ได้รับผลจากคุณ** | ผมจึงยังเรียกสัปดาห์ที่ 1 ว่า "ปิดสมบูรณ์" ไม่ได้ ดูหัวข้อ 6 |

## 1. Learning Objectives

1. ตรวจโค้ดของตัวเองอย่างเป็นระบบ และแก้บั๊กด้วยวิธี "เขียน test ให้ล้มก่อน"
2. อธิบาย interface ของ Go เทียบกับ C# ได้ถูกต้อง รวมถึงกับดัก typed-nil
3. ใช้สคริปต์ตรวจรวมที่ **ไม่ซ่อนสิ่งที่ข้าม**
4. แยกให้ออกระหว่าง "ผ่าน" "ล้ม" และ "ยังไม่ได้ตรวจ"

## 2. ตรวจโค้ดของตัวเอง

ผมอ่านโค้ดบทที่ 1–5 ทบทวน และพบบั๊กหนึ่งตัวที่ **ผมเองสอนไว้ในบทที่ 4 ว่าอย่าทำ**:

```go
// service.go (ก่อนแก้)
if len(in.Query) > 100 {     // len นับ "ไบต์"
	... "must be at most 100 characters"     // แต่ข้อความบอก "ตัวอักษร"
```

ภาษาไทย 1 ตัวอักษร = 3 ไบต์ ผู้ใช้ค้นหาคำไทยยาว 40 ตัวอักษร (120 ไบต์) จึงถูกปฏิเสธด้วยข้อความที่ผิดจากความจริง Test ที่เขียนก่อนแก้ล้มจริง:

```
--- FAIL: TestSearchQueryLengthCountsCharacters
    60 Thai characters (180 bytes) rejected: validation failed: query must be at most 100 characters
    100 characters rejected: validation failed: query must be at most 100 characters
```

แก้เป็น `utf8.RuneCountInString(in.Query) > 100` แล้ว test ผ่าน (และ `go test -race` ของทั้งสองแพ็กเกจผ่าน)

**บทเรียน:** ผู้เขียน (ผมเอง) ก็พลาดจุดเดียวกับที่เตือนผู้เรียน บั๊กแบบนี้เล็ดลอดเพราะ test เดิมใช้ข้อมูล ASCII ล้วน ถ้าระบบของคุณรองรับภาษาไทย **ข้อมูลทดสอบต้องมีภาษาไทย**

**ช่องว่างอื่นที่เห็นระหว่างตรวจ (ยังไม่แก้ บันทึกใน PROJECT_STATE):**

| ช่องว่าง | ผลกระทบ | แผน |
|---|---|---|
| ไม่มี auth / rate limit | ใครก็ `POST` ได้และเรียกถี่ได้ | W3–4 |
| `Service.CreateProduct` (เมธอดเก่า) ไม่ตรวจ ID ว่าว่าง | memory store รับ ID ว่าง ส่วน Postgres ปฏิเสธด้วย CHECK: พฤติกรรมต่างกัน | ตอนนี้มีแต่ test เรียกใช้; ควรลบเมื่อไม่มีใครใช้ |
| ลำดับเรียง `id` ขึ้นกับ collation ของ Postgres | Memory กับ Postgres อาจเรียงต่างกัน | ทดสอบกับฐานที่ใช้จริง |
| cursor ไม่ผูกกับตัวกรอง | เปลี่ยนตัวกรองกลางทางได้ผลที่ไม่คาดคิดแต่ไม่ผิด | บันทึกใน OpenAPI แล้ว |
| unknown-field ตรวจจากข้อความ error ของ `encoding/json` | ถ้า Go เปลี่ยนข้อความ จะกลายเป็น 400 ทั่วไป | มี test จับ |
| ไม่มี contract test เทียบ `openapi.yaml` กับพฤติกรรมจริง | สเปกกับโค้ดเบี่ยงได้ | W2 |

## 3. Interface ของ Go เทียบ C#

เป็นคำถามที่ Checkpoint W1 กำหนด คำตอบที่ถูกมีหลายชั้น:

| ประเด็น | C# | **Go** |
|---|---|---|
| การทำให้ type "เป็น" interface | **ประกาศเอง** `class Foo : IBar` (nominal) | **อัตโนมัติ** ถ้ามีเมธอดครบ (structural) ไม่มีคำว่า implements |
| ใครประกาศ interface | มักประกาศใกล้ตัว implementation หรือในไลบรารีกลาง เพราะ implementation ต้องอ้างถึงมัน | **ฝั่งผู้ใช้ (consumer)** ประกาศ: `catalog.Repository` อยู่ใน `catalog` ซึ่งไม่รู้จัก `postgres` เลย |
| ขนาดที่นิยม | interface ใหญ่ได้ | **เล็ก** (1–3 เมธอด) |
| การสืบทอด | class inheritance | **ไม่มี** ใช้ composition/embedding (เช่น `statusRecorder` ฝัง `http.ResponseWriter` ในบทที่ 2) |
| ความผิดพลาด | exception (`throw`/`catch`) | **ค่า** `error` ที่คืนกลับมา ตรวจด้วย `errors.Is/As` (`panic` ไว้กับ bug ที่กู้คืนไม่ได้) |
| ตรวจว่า type ครบเมธอด | คอมไพเลอร์ตรวจที่ประกาศ `: IBar` | ตรวจ **ตรงจุดที่ใช้** หรือเขียน `var _ Repository = (*MemoryRepository)(nil)` ให้ล้มตั้งแต่คอมไพล์ |

ผลในโปรเจกต์เรา: `postgres` package นำ `catalog.Repository` ไปใช้ได้โดย `catalog` ไม่ต้อง import มัน (ทิศทาง dependency ชี้เข้าหา domain) และเราเขียน `repotest` ที่รับ **อะไรก็ได้ที่มีเมธอดครบ** มารันได้ โดยไม่ต้องแก้ type ของใคร

### กับดัก typed-nil (ผมรันจริง)

Interface ใน Go คือคู่ `(ชนิด, ค่า)` interface จะเป็น `nil` ก็ต่อเมื่อ **ทั้งสองส่วนว่าง** ถ้าฟังก์ชันคืน `*ValidationError` ที่เป็น nil ใส่ใน `error` ชนิดจะไม่ว่าง:

```go
func validateBad(ok bool) error {
	var ve *ValidationError
	if !ok { ve = &ValidationError{"bad"} }
	return ve            // ← ห่อ nil pointer ในชนิด *ValidationError
}
func validateGood(ok bool) error {
	if !ok { return &ValidationError{"bad"} }
	return nil
}
```

```
bad : err == nil ? false | value: (*main.ValidationError)(nil)
good: err == nil ? true
errors.As on the typed-nil: true | ve == nil ? true
```

`validateBad(true)` (ข้อมูลถูกต้อง) คืนค่าที่ `err != nil` เป็นจริง → โค้ดเรียกจะตอบ "ผิดพลาด" ทั้งที่ไม่ผิด และยังพิมพ์ `(*main.ValidationError)(nil)` ให้งง

**กฎ:** ฟังก์ชันที่คืน `error` ให้ `return nil` ตรง ๆ ในทางสำเร็จ ห้ามคืนตัวแปรชนิด pointer ที่ยังเป็น nil `Product.Validate()` ของเรา (`return &ValidationError{...}` หรือ `return nil`) ทำถูกแล้ว

## 4. `scripts/verify.sh`

สคริปต์เดียวที่ตอบว่า "บนเครื่องนี้ทุกอย่างทำงานไหม" และ **ไม่ซ่อนสิ่งที่ข้าม**:

```bash
scripts/verify.sh                                         # ตรวจโค้ด
DATABASE_URL=... TEST_DATABASE_URL=... scripts/verify.sh  # + ตรวจฐานข้อมูล
```

ผลจริงบนเครื่องของผม (ยังไม่มี pgx):

```
NOTE: pgx is not in go.mod yet, so ./internal/postgres and ./cmd/api are NOT checked.
      Run:  go get github.com/jackc/pgx/v5 && go mod tidy ...
== summary
  gofmt                          PASS
  go vet                         PASS
  go test -race                  PASS
  database checks                SKIP
RESULT: no failures (SKIP means NOT verified)
```

สังเกตบรรทัดสุดท้าย: **"ไม่ล้ม" ไม่เท่ากับ "ผ่านทั้งหมด"** `SKIP` แปลว่ายังไม่ได้ตรวจ ถ้า test ฐานข้อมูลถูกข้าม (เช่น `TEST_DATABASE_URL` ไปไม่ถึง test) สคริปต์จะจับได้จากคำว่า `--- SKIP` และรายงานเป็น SKIP ไม่ใช่ PASS (ตรรกะนี้ **ยังไม่ได้ทดสอบ**)

## 5. ผู้สัมภาษณ์ Go มักถามอะไรจากโค้ดแบบนี้

ตอบจากโค้ดจริงของเรา (ลองตอบเองก่อนอ่านบรรทัดใต้):

1. *ทำไม `Repository` อยู่ในแพ็กเกจ `catalog` ไม่ใช่ `postgres`* → ผู้ใช้ประกาศ interface; ทิศ dependency ชี้เข้า domain
2. *`context` ยกเลิก query ได้อย่างไร* → ไม่ได้ฆ่าอะไร มันเป็นสัญญาณที่โค้ดต้องตรวจเอง (`ctx.Err()`; pgx รับ ctx และ `wrapErr` รายงานสาเหตุ)
3. *ทำไม `rows.Err()` ต้องเช็ค* → `Next()` คืน `false` ทั้งตอนจบและตอนพัง
4. *OFFSET กับ keyset ต่างกันอย่างไร* → ต้นทุนและความถูกต้องเมื่อมีการแทรก (บทที่ 5)
5. *ทำไมฟิลด์ใน error ชื่อ `price_satang` ทั้งที่ domain ใช้ `price`* → ชั้น HTTP แปลชื่อเป็นของ client
6. *typed-nil คืออะไร* → หัวข้อ 3
7. *ทำไม ID ให้ server ออก* → upsert จะถูกเขียนทับ; ID ต้องเดาไม่ได้
8. *ข้อแลกเปลี่ยนของ CHECK constraint ซ้ำกับ Validate* → Service ให้ข้อความดี DB เป็นตาข่ายนิรภัย

## 6. Checkpoint W1: ตรวจเทียบ ROADMAP

| เกณฑ์ใน ROADMAP | สถานะ |
|---|---|
| `go test ./...` ผ่าน | ⚠️ **ผ่านเฉพาะ `catalog` และ `httpapi`** ที่ผมรันได้ `internal/postgres` และ `cmd/api` ต้อง `go get` pgx แล้วรัน `scripts/verify.sh` บนเครื่องคุณ |
| อธิบาย interface ของ Go ต่างจาก C# ได้ | 📝 หัวข้อ 3 เป็นเนื้อหา แต่ **คุณต้องอธิบายเองได้** → Exercise ด้านล่าง |
| Platform เปิดบทเรียนและ Mark Complete ได้ | ⏭️ **ข้าม** ตามที่คุณเลือกให้เริ่มบทเรียนเลย (Prompt 02/03 ไม่ได้ทำ บทเรียนมี frontmatter พร้อมไว้) |

**ชั่วโมง (ประมาณการ ไม่ใช่เวลาที่วัดจริง):** บทที่ 1–5 รวม 18.5 ชม. ตามค่า `estimated_hours` + บทนี้ 3 = **21.5 ชม.** แผน W1 คือ 21 ชม. โดยในนั้นกัน 6 ชม. ไว้ให้ Platform ที่ยังไม่ได้ทำ ดังนั้นเนื้อหา Go/Postgres ใช้ไปเกินงบ 15 ชม. ของส่วนนั้นประมาณ 6.5 ชม. ในทางปฏิบัติคุณมีเวลา "คืน" จาก Platform ที่ข้ามไป 6 ชม. มาชดเชยได้ แต่ **ถ้าเวลาจริงที่คุณใช้ต่างจากนี้ ให้บอกผม** เพราะแผน 8 สัปดาห์ขึ้นกับตัวเลขนี้

**ข้อตัดสินใจก่อนเข้า W2:** จะรอให้คุณยืนยัน Postgres บนเครื่องก่อน หรือเดินต่อ? W2 ใน ROADMAP มี "Integration Test กับ Postgres จริง" 3 ชม. ซึ่งต้องการ pgx ที่ใช้ได้ ผมเสนอ: เดินหน้า React (ไม่พึ่ง pgx) ไปก่อน และกลับมาทำ integration test เมื่อคุณส่งผลมา

## 7. Common Mistakes

| ความผิดพลาด | ผลที่เกิด | วิธีที่ถูก |
|---|---|---|
| ตรวจโค้ดตัวเองแล้วบอกว่า "ผ่าน" โดยไม่รัน | บั๊กหลุด | เขียน test ให้ล้มก่อน |
| ทดสอบด้วยข้อมูล ASCII อย่างเดียวในระบบภาษาไทย | บั๊ก byte/rune หลุด | ใส่ภาษาไทยในข้อมูลทดสอบ |
| `return ptr` ที่เป็น nil ในฟังก์ชันที่คืน `error` | `err != nil` เป็นจริงทั้งที่สำเร็จ | `return nil` ตรง ๆ |
| นับ "SKIP" เป็นผ่าน | เชื่อว่าตรวจแล้วทั้งที่ไม่ได้ตรวจ | สรุปผลแยก PASS/FAIL/SKIP |
| ถือว่า coverage สูง = test ดี | บั๊กยังหลุด (ตัวอย่างข้างบน: coverage 83% แต่ไม่มี test ไทย) | ออกแบบ test จากพฤติกรรมที่เสี่ยง |
| บอกว่าสัปดาห์ปิดแล้วทั้งที่ยังไม่ได้ตรวจส่วนหลัก | ความมั่นใจปลอม | ระบุสถานะรายส่วน |

## 8. Exercise — จับ typed-nil

**โจทย์:** เขียน test ที่ล้มเมื่อฟังก์ชันคืน typed-nil ใน `error` โดยไม่ต้องแก้ `catalog`

1. สร้างไฟล์ `typednil_test.go` ใน `internal/catalog` ที่มี `validateBad` ตามหัวข้อ 3 (ใช้ `*ValidationError` ของเรา)
2. เขียน test ที่เรียก `validateBad(true)` แล้วตรวจ `err != nil` ว่าเป็นจริง **และ** `errors.As(err, &ve)` ได้ `ve == nil` อธิบายในคอมเมนต์ว่าทำไมสองข้อนี้ขัดสัญชาตญาณ
3. เขียน `validateGood` และ test ที่ได้ `err == nil`

**ผลที่ควรได้:** `go test ./internal/catalog` ผ่านทั้งสอง และคุณอธิบายได้ว่าทำไมอันแรกพิสูจน์บั๊ก

<details><summary>เฉลย (โปรแกรมสาธิตด้านบนรันจริงแล้ว; โครง test ตามนี้)</summary>

```go
func TestTypedNilInsideError(t *testing.T) {
	err := validateBad(true) // input is valid: we expect no error...
	if err == nil {
		t.Fatal("unexpected: the interface is nil")
	}
	// ...but err is NOT nil: it holds (type *ValidationError, value nil).
	var ve *ValidationError
	if !errors.As(err, &ve) || ve != nil {
		t.Errorf("want a typed nil, got ve=%v", ve)
	}
}

func TestReturningNilDirectly(t *testing.T) {
	if validateGood(true) != nil {
		t.Error("want a real nil error")
	}
}
```

หมายเหตุ: ผมรันเฉพาะโปรแกรมสาธิต (ผลในหัวข้อ 3) ไม่ได้รัน test ในรูปนี้ในสำเนาแยก ถ้าคอมไพล์ไม่ผ่านบนเครื่องคุณ บอกผมได้
</details>

## 9. Knowledge Check

**1. ใน Go ต้องเขียนอะไรเพื่อให้ `MemoryRepository` "เป็น" `Repository`**
<details><summary>เฉลย</summary>ไม่ต้องเขียน ถ้ามีเมธอด <code>Get</code>, <code>Search</code>, <code>Save</code> ที่ลายเซ็นตรง ก็เป็นโดยอัตโนมัติ เราเขียน <code>var _ Repository = (*MemoryRepository)(nil)</code> เพียงเพื่อให้คอมไพเลอร์ฟ้องเร็วถ้าลายเซ็นเปลี่ยน</details>

**2. ทำไมการประกาศ interface ฝั่งผู้ใช้ทำให้เปลี่ยน database ง่ายกว่า**
<details><summary>เฉลย</summary><code>catalog</code> ไม่ import <code>postgres</code> เลย ทิศ dependency ชี้เข้าหา domain การเพิ่ม implementation ใหม่ไม่ต้องแก้ <code>catalog</code> และเรามี contract suite ตรวจว่ามันทำงานเหมือนกัน</details>

**3. `validateBad(true) == nil` ให้ค่าอะไร และทำไม**
<details><summary>เฉลย</summary><code>false</code> interface <code>error</code> ถือคู่ (ชนิด, ค่า) ชนิดคือ <code>*ValidationError</code> (ไม่ว่าง) แม้ค่าจะเป็น nil ตัว interface จึงไม่ใช่ nil</details>

**4. Coverage 93% แปลว่าอะไร และไม่ได้แปลว่าอะไร**
<details><summary>เฉลย</summary>93% ของบรรทัดถูกรันระหว่าง test แต่ไม่ได้บอกว่าตรวจพฤติกรรมที่เสี่ยง ตัวอย่างในบทนี้: <code>catalog</code> มี coverage 83% แต่บั๊ก byte/rune หลุด เพราะไม่มี test ที่ใช้ข้อความภาษาไทย</details>

**5. สรุปของ `verify.sh` ว่า "no failures" แต่มี `SKIP` อยู่ หมายความว่าอย่างไร**
<details><summary>เฉลย</summary>ไม่มีอะไรล้ม แต่บางส่วน <b>ยังไม่ได้ตรวจ</b> อย่าอ้างว่าระบบผ่านทั้งหมด</details>

## 10. References

| แหล่ง | ใช้ยืนยันอะไร | สถานะ |
|---|---|---|
| โปรแกรมสาธิต typed-nil และ test ในบทนี้ | พฤติกรรมของ interface/nil | ✅ รันบน go1.24.7 |
| Go FAQ เรื่อง "Why is my nil error value not equal to nil?" | คำอธิบายทางการของ typed-nil | **ไม่ได้เปิดอ่านใน session นี้** (ข้อมูลในบทมาจากการรันจริง) |
| Effective Go / Go Code Review Comments (เรื่อง interface ฝั่งผู้ใช้) | แนวปฏิบัติ "accept interfaces, return structs" และ interface ขนาดเล็ก | **ไม่ได้เปิดอ่านใน session นี้** ข้ออ้างในตาราง C# เป็นความเข้าใจทั่วไปของผม ตรวจเอกสาร C# ได้เองถ้าต้องการอ้างอิงในงานสัมภาษณ์ |

---

**บทถัดไป (W2):** บทที่ 7 — TypeScript ที่ใช้จริง และ React เทียบ Vue Composition API: สร้างหน้ารายการสินค้าแรกที่เรียก `GET /products` (พร้อม loading / error / empty / "โหลดเพิ่ม" ด้วย `next_cursor`) ถ้าคุณเตรียมไว้: ต้องมี Node.js บนเครื่อง และผมต้องเลือกวิธีรัน (Vite) ซึ่งต้องตรวจเวอร์ชันล่าสุดก่อน (ใน sandbox ของผม npm ติดตั้งไม่ได้ ตามข้อจำกัดเครือข่าย) บทนั้นจึงอาจต้องให้คุณรันคำสั่งสร้างโปรเจกต์เองและผมทบทวนโค้ดจากผลที่คุณส่ง
