---
id: w1-04-post-products-validation-openapi
phase: go-backend
week: 1
title: "POST /products: รับ JSON จากโลกภายนอกอย่างปลอดภัย และเขียน OpenAPI"
tier: must
estimated_hours: 3.5
prerequisites: [w1-01-go-fundamentals, w1-02-context-and-http]
capstone_milestone: M1
outcome: "POST /products ที่ตอบ 201 + Location, ปฏิเสธ body ที่ผิดทุกแบบด้วยสถานะที่ถูกต้อง, และ openapi.yaml ที่ตรงกับโค้ด"
tested_with: "go1.24.7, stdlib เท่านั้น (ไม่ต้องใช้ pgx หรือ Postgres)"
last_verified: 2026-12-05
---

# บทที่ 4 — `POST /products`

ถึงตอนนี้ API ของเราอ่านอย่างเดียว บทนี้เปิดประตูให้ **ข้อมูลจากภายนอกเข้ามา** ซึ่งเป็นจุดที่ API ส่วนใหญ่พัง: body ใหญ่เกินไป, JSON ผิดรูป, ฟิลด์สะกดผิดแล้วถูกเมินเงียบ ๆ, ลูกค้าส่ง `id` มาทับของเดิม ทุกข้อเหล่านี้ Agent ภายนอกก็ทำได้ (และมักทำโดยไม่ตั้งใจ)

## สถานะการทดสอบ

บทนี้ใช้ **standard library อย่างเดียว** จึงทดสอบได้ครบ ต่างจากบทที่ 3

| ส่วน | สถานะ |
|---|---|
| โค้ดทั้งหมดในบทนี้ | ✅ `go vet`, `gofmt`, `go test -race -count=3` ผ่าน (แพ็กเกจ `catalog`, `httpapi`) |
| `curl` กับ server จริง (201, 422, 400, 415, 413) | ✅ รันจริง ผลในหัวข้อ 6 คือ output ที่จับมา |
| เฉลย Exercise | ✅ ใส่ใน `api/` แล้วตามคำขอผู้เรียน (8 ธ.ค. 2026) |
| `openapi.yaml` | ⚠️ ตรวจแค่ว่า YAML อ่านได้, `$ref` ไม่ขาด, และ method+path ตรงกับ `HandleFunc` ในโค้ดทุกตัว **ยังไม่ได้รันผ่านตัวตรวจ OpenAPI จริง** (ใน sandbox ไม่มี) |
| `cmd/api` และ `internal/postgres` | ⚠️ ยัง build ไม่ผ่านจนกว่าคุณจะ `go get` pgx (ค้างจากบทที่ 3) ผมรันบทนี้ด้วย server ชั่วคราวแบบ memory store ที่ลบทิ้งแล้ว บนเครื่องคุณใช้ `go run ./cmd/api` ได้หลัง `go get` |

> **ข้อควรระวังใหญ่:** `POST /products` ตอนนี้ **ไม่มีการยืนยันตัวตน** ใครเข้าถึงพอร์ตได้ก็สร้างสินค้าได้ รันบนเครื่องตัวเองเท่านั้น อย่า deploy ก่อนทำ auth (W4)

## 1. Learning Objectives

1. อ่าน JSON body อย่างเข้มงวด: จำกัดขนาด, ตรวจ `Content-Type`, ปฏิเสธฟิลด์แปลกปลอม, ปฏิเสธข้อมูลต่อท้าย
2. เลือกสถานะ HTTP ให้ถูก: 400 / 413 / 415 / 422 และบอกได้ว่าต่างกันอย่างไร
3. ให้ **เซิร์ฟเวอร์** เป็นผู้ออก ID และอธิบายได้ว่าทำไม
4. ตอบ `201 Created` พร้อม `Location`
5. แยก "รูปแบบของ request" (DTO) ออกจาก "กฎธุรกิจ" (Service) และแปลชื่อฟิลด์ให้ client เข้าใจ
6. เขียน OpenAPI 3.1 สำหรับ endpoint และรักษาให้ตรงกับโค้ด

## 2. ภาพรวม

```
Client ──POST /products──▶ decodeJSON ──▶ createProduct ──▶ Service.AddProduct ──▶ Repository.Save
                           (รูปแบบ: 400/413/415)            (กฎธุรกิจ: 422, ออก ID)
```

เส้นแบ่งที่ต้องจำ: **`httpapi` ตัดสินว่า "อ่านเข้าใจไหม"** ส่วน **`catalog` ตัดสินว่า "ยอมรับได้ไหม"**

| สถานะ | ความหมาย | ตัวอย่างในบทนี้ |
|---|---|---|
| 400 Bad Request | อ่านไม่เข้าใจ | JSON พัง, ชนิดผิด (`"price_satang":"100"`), ฟิลด์ที่ไม่รู้จัก |
| 413 Content Too Large | body ใหญ่เกินกำหนด | เกิน 64 KiB |
| 415 Unsupported Media Type | ไม่ใช่ `application/json` | ส่งแบบ form |
| 422 Unprocessable Content | อ่านเข้าใจ แต่ผิดกฎ | `price_satang: 0`, ชื่อว่าง |

> ผมใช้ชื่อสถานะตามที่โค้ดทดสอบ (`http.StatusRequestEntityTooLarge` ในไลบรารี Go; ชื่ออย่างเป็นทางการของ RFC 9110 ปัจจุบันคือ "Content Too Large" / "Unprocessable Content" ซึ่งผมไม่ได้เปิด RFC เพื่อตรวจในบทนี้ ตัวเลขเหมือนกัน)

## 3. อ่าน body ให้ปลอดภัย: `decodeJSON`

`internal/httpapi/decode.go`:

```go
const maxBodyBytes = 64 << 10 // 64 KiB

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return &bodyError{http.StatusUnsupportedMediaType, `Content-Type must be application/json`}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return classifyDecodeError(err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		... // 413 ถ้าเป็น MaxBytesError, ไม่งั้น 400 "single JSON object"
	}
	return nil
}
```

ทีละบรรทัด:

1. **`mime.ParseMediaType`** แทนการเทียบสตริงตรง ๆ เพราะ `application/json; charset=utf-8` ต้องผ่าน (ทดสอบแล้ว)
2. **`http.MaxBytesReader`** ไม่ใช่ `io.LimitReader` เพราะมันคืน `*http.MaxBytesError` ที่เรารู้ว่าต้องตอบ 413 และบอก server ให้ปิด connection แทนที่จะอ่านไฟล์ยักษ์ต่อ ถ้าไม่จำกัดเลย client ส่ง body หลาย GB ให้ server กินหน่วยความจำได้ ขนาด 64 KiB เกินพอ: คำอธิบายสูงสุด 2,000 ตัวอักษร ไทย 3 ไบต์/ตัว ≈ 6 KB
3. **`DisallowUnknownFields`** ถ้าไม่เปิด `{"name":"x","pirce":5}` จะถูกรับโดยเงียบ ๆ ราคาเป็น 0 แล้วโดน 422 ที่ทำให้งงว่า "ก็ส่งราคามาแล้ว" ข้อแลกเปลี่ยน: เมื่อภายหลังเพิ่มฟิลด์ใหม่ให้ response client เก่าต้องไม่ส่งฟิลด์ใหม่ (ที่ฝั่ง request ถือว่าปลอดภัยกว่า)
4. **Decode ครั้งที่สอง** `Decoder` อ่านค่า JSON ทีละค่า `{"a":1}{"b":2}` หรือ `{...} xyz` จะผ่านการ decode ครั้งแรกแล้วส่วนท้ายถูกเมินเงียบ ๆ ถ้าไม่เช็คว่าครั้งที่สองได้ `io.EOF`
5. **ไม่ส่งข้อความ error ของ `encoding/json` ตรง ๆ** `classifyDecodeError` แปลเป็นข้อความที่ผมคุมเอง ยกเว้นเคสฟิลด์ไม่รู้จัก ซึ่ง `encoding/json` ไม่มี error ชนิดเฉพาะ (ผมเทียบกับข้อความขึ้นต้น `json: unknown field ` ซึ่งเปราะบางถ้า Go เปลี่ยนข้อความ — แต่ test `unknown field (typo)` จะล้มทันทีถ้าเกิดขึ้น และ detail ที่ส่งกลับมีแค่ชื่อฟิลด์ที่ client ส่งมาเอง)

**ชนิดข้อมูลช่วยตรวจให้ฟรี:** ฟิลด์ `PriceSatang int64` ทำให้ `"100"` (string), `1.5` (ทศนิยม) และ `1e30` (ใหญ่เกิน) ถูกปฏิเสธเป็น 400 โดยไม่ต้องเขียนโค้ดตรวจ (มี test ครอบทั้งสามแบบ)

**ถ้าฟิลด์หายไป?** Go ให้ zero value: `price_satang` หายไป = 0 → Service ตอบ 422 "must be greater than 0" (ถูกต้อง); `stock` หายไป = 0 ซึ่งเราตั้งใจให้ยอมรับ (สินค้าใหม่ยังไม่มีของ) ถ้าอนาคตต้องแยก "ไม่ส่ง" กับ "ส่ง 0" ให้ใช้ `*int`

## 4. Handler และ Service

```go
type createProductRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceSatang int64  `json:"price_satang"`
	Stock       int    `json:"stock"`
}
```

ไม่มี `id` และไม่มี `in_stock` **โดยเจตนา** ถ้า client ส่งมา `DisallowUnknownFields` จะปฏิเสธเป็น 400

**ทำไมเซิร์ฟเวอร์เป็นผู้ออก ID:** `Repository.Save` เป็น upsert ถ้ายอมให้ client เลือก `id` แล้วส่ง `"id":"p1"` มา มันจะ **เขียนทับสินค้าเดิม** (มี test `CannotOverwriteExisting` พิสูจน์ว่าไม่เกิด) `catalog/id.go` ออก ID แบบ `p_` + 128 บิตสุ่มจาก `crypto/rand` (hex 32 ตัว) ซึ่งเดาไม่ได้และชนกันในทางปฏิบัติไม่ได้ (test สร้าง 50 ตัวไม่ซ้ำ ซึ่งแค่ตรวจว่าไม่พังชัด ๆ ไม่ใช่การพิสูจน์ความไม่ซ้ำ)

> `crypto/rand` ไม่ใช่ `math/rand` ID ที่คาดเดาได้ทำให้คนไล่ดึงข้อมูลของคนอื่นได้ (ในบทที่ 6 เรื่อง Order จะสำคัญมาก)

**`Service.AddProduct`** รับ `NewProduct` (ไม่มี ID) → ตัดช่องว่างหัวท้าย → `Validate()` → ออก ID → `Save` → คืน `Product` ที่มี ID เมธอดเดิม `CreateProduct` ยังอยู่ (ใช้ใน test บทที่ 1) แต่ REST เรียกตัวใหม่

**กฎใหม่ใน `Validate`:** ชื่อไม่เกิน 200 ตัวอักษร, คำอธิบายไม่เกิน 2,000 นับด้วย `utf8.RuneCountInString` **ไม่ใช่ `len`** เพราะ `len` นับไบต์: ชื่อไทย 100 ตัวอักษร = 300 ไบต์ จะถูกปฏิเสธผิด ๆ (test `LengthLimitsCountCharactersNotBytes`: ไทย 200 ตัว = 201, 201 ตัว = 422)

**แปลชื่อฟิลด์:** Domain เรียก `price` แต่ client ส่งและอ่านว่า `price_satang` ถ้า error บอก `"field":"price"` agent จะงงว่าฟิลด์ไหน จึงมี `publicFieldName` แปลใน `writeError` จุดเดียว

**201 + Location:**

```go
w.Header().Set("Location", "/products/"+p.ID)
h.writeJSON(w, r, http.StatusCreated, toDTO(p))
```

ตั้ง header **ก่อน** `WriteHeader` (ซึ่ง `writeJSON` เรียกข้างใน) ไม่งั้น header หาย

**สิ่งที่ POST นี้ยังไม่ทำ:** มัน **ไม่ idempotent** ส่งซ้ำ 2 ครั้ง = 2 สินค้า (Agent ที่ retry เมื่อ timeout จะสร้างซ้ำ) กลไกแก้คือ `Idempotency-Key` ซึ่งจะทำตอน Checkout (W5–6) ที่ซ้ำแล้วเสียเงินจริง ๆ

## 5. OpenAPI

`api/openapi.yaml` อธิบาย 4 endpoint, schema `Product` / `CreateProductRequest` / `Problem` และ response error ที่ใช้ร่วมกัน ใช้เวอร์ชัน **3.1.0** ซึ่งเครื่องมือส่วนใหญ่รองรับ (มี 3.2.0 ออกแล้ว: Swagger ประกาศรองรับ 10 เม.ย. 2026 แต่เราไม่ได้ใช้ความสามารถที่ต้องการมัน)

จุดสำคัญ:

- `additionalProperties: false` ใน `CreateProductRequest` สะท้อนพฤติกรรม `DisallowUnknownFields` ของโค้ด
- ความยาว/ขอบเขต (`maxLength`, `exclusiveMinimum: 0`) ต้องตรงกับ `Validate`
- ทุก error อ้าง schema `Problem` ที่ตรงกับ `problem.go`
- **spec กับโค้ดอาจเบี่ยงจากกัน** ผมตรวจด้วยสคริปต์สั้น ๆ ว่า method+path ใน spec ตรงกับ `HandleFunc` ทุกตัว แต่ **ไม่ได้ตรวจ schema กับพฤติกรรมจริงอัตโนมัติ** นั่นคือสิ่งที่ควรทำเพิ่ม (contract test) ใน W2

**ทำไม OpenAPI สำคัญกับโปรเจกต์นี้:** มันคือ "คู่มือที่เครื่องอ่านได้" ของ API เมื่อถึงบท MCP (W5) เราจะอธิบาย tool ให้ agent ด้วยข้อมูลชุดเดียวกัน (ชื่อ ชนิด ขอบเขตของแต่ละฟิลด์) และ spec ที่ตรงกับโค้ดก็คือสิ่งแรกที่ผู้สัมภาษณ์เปิดดูใน portfolio

## 6. รันและดูผลจริง

Server ชั่วคราวแบบ memory store (ผลด้านล่างจับจากการรันจริง; `request_id` และ `id` จะต่างกันทุกครั้ง):

```
$ curl -si -X POST localhost:8080/products -H 'Content-Type: application/json' \
    -d '{"name":"Mechanical Keyboard","description":"Brown switches","price_satang":249000,"stock":3}'
HTTP/1.1 201 Created
Content-Type: application/json
Location: /products/p_5bdaf80c6c1b4c677871ef3790c63122

{"id":"p_5bdaf80c6c1b4c677871ef3790c63122","name":"Mechanical Keyboard","description":"Brown switches","price_satang":249000,"stock":3,"in_stock":true}

$ curl -s -X POST .../products -H 'Content-Type: application/json' -d '{"name":" ","price_satang":0}'
{"type":"about:blank","title":"Unprocessable Entity","status":422,"detail":"the request is well-formed but breaks validation rules","errors":[{"field":"name","message":"must not be empty"},{"field":"price_satang","message":"must be greater than 0"}],"request_id":"..."}

$ curl -s -X POST .../products -H 'Content-Type: application/json' -d '{"name":"x","pirce":1}'
{"type":"about:blank","title":"Bad Request","status":400,"detail":"request body contains an unknown field: \"pirce\"","request_id":"..."}

$ curl -s -o /dev/null -w '%{http_code}\n' -X POST .../products -d 'name=x'
415

# body 70,000 ตัวอักษร
{"type":"about:blank","title":"Request Entity Too Large","status":413,"detail":"request body must be at most 65536 bytes","request_id":"..."}
```

บนเครื่องคุณ (หลัง `go get` ตามบทที่ 3): `go run ./cmd/api` แล้วใช้คำสั่งเดียวกัน หรือไม่อยากแตะ pgx ก็รันเฉพาะ test: `go test -race -count=1 ./internal/httpapi ./internal/catalog`

ถ้าใช้ `-store postgres` สินค้าที่สร้างจะอยู่รอดหลังรีสตาร์ท (**ยังไม่ได้ทดสอบ** เพราะ pgx)

## 7. Common Mistakes

| ความผิดพลาด | ผลที่เกิด | วิธีที่ถูก |
|---|---|---|
| ไม่จำกัดขนาด body | client ส่ง GB ทำ server หน่วยความจำหมด | `http.MaxBytesReader` |
| ไม่เปิด `DisallowUnknownFields` | typo ถูกเมินเงียบ ๆ | เปิด |
| decode ครั้งเดียว ไม่เช็คส่วนท้าย | `{...}garbage` ผ่าน | decode ซ้ำแล้วต้องได้ `io.EOF` |
| ให้ client ส่ง `id` ตอนสร้าง | เขียนทับของเดิมผ่าน upsert | server ออก ID |
| ใช้ `math/rand` ออก ID | ID เดาได้ | `crypto/rand` |
| ใช้ `len(s)` นับตัวอักษร | ปฏิเสธชื่อไทยที่ยังสั้นอยู่ | `utf8.RuneCountInString` |
| ใช้ 400 กับทุกอย่าง | client แยกไม่ออกว่าควรแก้ข้อมูลหรือแก้รูปแบบ | 400 อ่านไม่เข้าใจ / 422 ผิดกฎ |
| ส่ง `err.Error()` ของ decoder ตรง ๆ | รั่วรายละเอียดภายใน | แปลเป็นข้อความที่คุมเอง |
| ตั้ง `Location` หลัง `WriteHeader` | header หาย | ตั้งก่อนเสมอ |
| ชื่อฟิลด์ใน error ไม่ตรงกับที่ client ส่ง | agent แก้ผิดฟิลด์ | แปลชื่อที่ชั้น HTTP |
| แก้โค้ดโดยไม่แก้ `openapi.yaml` | สเปกโกหก | แก้คู่กันใน commit เดียว |

## 8. Security Considerations

- **ไม่มี auth** ผู้ใช้ใครก็สร้างสินค้าได้ (ดูกล่องด้านบน) ยังไม่มีการจำกัดอัตรา (rate limit) ใน API ด้วย
- **ขอบเขตทุกชั้น:** body ≤ 64 KiB, ชื่อ ≤ 200, คำอธิบาย ≤ 2,000, `Validate` ยังไม่จำกัดค่าสูงสุดของ `price_satang` และ `stock` (ค่า `int64` ใหญ่มากผ่านได้ → Exercise)
- **`Content-Type` ที่เข้มงวด** ลดความเสี่ยงที่เบราว์เซอร์ส่งฟอร์มข้ามเว็บ (CSRF แบบ simple request) มาสร้างสินค้า แต่ **ไม่ใช่การป้องกัน CSRF** เมื่อถึงบท Auth ที่ใช้ session cookie ต้องมีมาตรการแยก
- **ข้อมูลของ client ถือว่าไม่น่าเชื่อถือ** ทั้ง `name` และ `description` ถูกเก็บตามที่ส่งมา (ตัดช่องว่างเท่านั้น) UI ต้อง escape ตอนแสดง (React ทำให้โดยค่าเริ่มต้นถ้าไม่ใช้ `dangerouslySetInnerHTML`)
- **คำอธิบายสินค้าที่ Agent จะอ่าน** อาจมีข้อความที่พยายามสั่ง LLM (prompt injection) นี่คือความเสี่ยงของระบบ agentic ที่เราจะกลับมาในบท MCP ตอนนี้แค่รู้ว่าข้อมูลนี้ผู้ใช้ใครก็ใส่ได้
- **error ไม่รั่วข้อมูลภายใน** ข้อความ decoder ถูกแปล และ error ที่ไม่รู้จักตอบ 500 ทั่วไป (บทที่ 2)

## 9. Exercise — ขอบเขตราคา

**โจทย์:** ปฏิเสธราคาเกิน 100,000,000 สตางค์ (1 ล้านบาท) ด้วย 422 และชื่อฟิลด์ `price_satang`

ขั้นตอน (เขียน test ก่อน):

1. เขียน test ใน `httpapi` ที่ POST `price_satang` = 100000000 (ต้อง 201) และ 100000001 (ต้อง 422) ยืนยันว่า test ล้ม
2. แก้ `catalog` ให้ผ่าน โดยไม่แตะ `httpapi/handler.go`
3. อัปเดต `openapi.yaml` (`maximum`)

**ผลที่ควรได้:** `go test ./...` ผ่าน และ `curl` ราคา 100000001 ได้ 422

<details><summary>เฉลย (รันจริงในสำเนาแยก)</summary>

`catalog/product.go`:

```go
const MaxPrice = Money(100_000_000)
...
if p.Price > MaxPrice {
	problems = append(problems, FieldError{Field: "price", Message: "must be at most 100000000 satang (1,000,000 baht)"})
}
```

ไม่ต้องแก้ handler เพราะ `publicFieldName` แปล `price` → `price_satang` อยู่แล้ว และ `writeError` จัดการ `*ValidationError` ทุกชนิด

`openapi.yaml`: เพิ่ม `maximum: 100000000` ใน `price_satang` ของ `CreateProductRequest`

ผลที่รัน: 100000000 → 201, 100000001 → 422 ✓ (ใส่ใน `api/` แล้วตามคำขอผู้เรียน (8 ธ.ค. 2026))
</details>

## 10. Knowledge Check

**1. `{"name":"x","price_satang":1}{"name":"y"}` ถูก decode ครั้งเดียวด้วย `json.Decoder` จะเกิดอะไร และแก้อย่างไร**
<details><summary>เฉลย</summary>object แรกถูกรับ ส่วนที่เหลือถูกเมินเงียบ ๆ แก้โดย <code>Decode</code> อีกครั้งแล้วต้องได้ <code>io.EOF</code> มิฉะนั้นตอบ 400</details>

**2. `"price_satang": 0` กับ `"price_satang": "abc"` ควรตอบสถานะใด และทำไมต่างกัน**
<details><summary>เฉลย</summary>0 → 422 (อ่านเข้าใจแต่ผิดกฎธุรกิจ, Service ตัดสิน) · "abc" → 400 (ชนิดผิด อ่านเข้าใจไม่ได้, ชั้น HTTP ตัดสิน)</details>

**3. ทำไมไม่รับ `id` จาก client ตอน POST**
<details><summary>เฉลย</summary><code>Save</code> เป็น upsert ถ้า client ระบุ id ของสินค้าที่มีอยู่จะเขียนทับ และ id ที่ client เลือกอาจเดาได้ ให้เซิร์ฟเวอร์ออก id สุ่มด้วย <code>crypto/rand</code></details>

**4. ชื่อสินค้าภาษาไทย 150 ตัวอักษร (450 ไบต์) จะผ่านกฎ "ไม่เกิน 200" ไหม ถ้านับด้วย `len`**
<details><summary>เฉลย</summary>ไม่ผ่านผิด ๆ (450 > 200) ต้องนับตัวอักษรด้วย <code>utf8.RuneCountInString</code> (150 ≤ 200 ผ่าน)</details>

**5. ถูกหรือผิด: `DisallowUnknownFields` กับ `additionalProperties: false` ใน OpenAPI คือสิ่งเดียวกัน**
<details><summary>เฉลย</summary>เป็นกฎเดียวกันแต่อยู่คนละที่: อันแรกบังคับที่โค้ดจริง อันหลังบรรยายในสเปก ไม่มีอะไรบังคับให้สองที่ตรงกัน (ถ้าไม่มี contract test) จึงต้องแก้คู่กันเสมอ</details>

**6. client ส่ง POST แล้ว timeout และส่งซ้ำ จะเกิดอะไรกับ API ปัจจุบัน**
<details><summary>เฉลย</summary>ได้สินค้า 2 ชิ้น เพราะ POST ไม่ idempotent และเรายังไม่มี <code>Idempotency-Key</code> (จะทำตอน Checkout)</details>

## 11. References

| แหล่ง | ใช้ยืนยันอะไร | สถานะ |
|---|---|---|
| เอกสาร Go `net/http` (`MaxBytesReader`, `MaxBytesError`), `encoding/json` (`Decoder.DisallowUnknownFields`, `UnmarshalTypeError`), `mime`, `crypto/rand` | พฤติกรรมของ API เหล่านี้ | **ยืนยันด้วยการรัน test บน go1.24.7** ไม่ได้เปิดอ่านเอกสารออนไลน์ซ้ำ |
| [Swagger blog: OpenAPI 3.2.0 support](https://swagger.io/blog/swagger-launches-support-for-openapi-3-2-0/) | มี OpenAPI 3.2.0 และเครื่องมือเริ่มรองรับ (โพสต์ 10 เม.ย. 2026) | เปิดอ่านแล้ว 2026-12-05 (ไม่ระบุวันที่ออกสเปก) |
| RFC 9110 (ความหมายของ 400/413/415/422) และ RFC 9457 | ชื่อสถานะทางการ / Problem Details | **ยังไม่ได้เปิดอ่านซ้ำในบทนี้** (RFC 9457 ใช้ในบทที่ 2 แล้ว) |
| สเปก OpenAPI 3.1 (spec.openapis.org) | โครงสร้างของ `openapi.yaml` | **เปิดไม่ได้ใน session นี้** เขียนจากความรู้เดิม และยังไม่ได้รันผ่านตัวตรวจ |

---

**บทถัดไป:** บทที่ 5 — Pagination (`limit`/cursor) เปลี่ยน `Repository` interface แล้วแก้ทั้ง Memory และ Postgres พร้อมอัปเดต contract suite และ OpenAPI ผมเลื่อนเรื่องนี้จากบทนี้ เพราะมันต้องแก้โค้ด pgx ที่ผมยังคอมไพล์จริงไม่ได้ ถ้าคุณยืนยัน checklist บทที่ 3 ผ่านแล้ว การแก้จะมั่นใจกว่ามาก
