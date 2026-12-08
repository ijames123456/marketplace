---
id: w2-08-openapi-contract-test
phase: backend
week: 2
title: "Contract test: ให้เครื่องตรวจว่า API ตรงกับ openapi.yaml"
tier: must
estimated_hours: 2
prerequisites: [w1-04-post-products-validation-openapi, w1-05-pagination]
capstone_milestone: M1
outcome: "go test ล้มเมื่อ response ของ handler ไม่ตรงกับ openapi.yaml"
tested_with: "Go 1.27.4 (windows) · Go 1.25.14 (docker, -race) · libopenapi-validator 0.14.0 · libopenapi 0.38.6"
last_verified: 2026-12-08
---

# บทที่ 8 — Contract test ของ OpenAPI

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...` | ✅ |
| `go test -race -count=3 ./...` ใน `golang:1.25` | ✅ |
| ลองเปลี่ยนชื่อฟิลด์ใน `handler.go` ชั่วคราว | ✅ test ล้มตามคาด |
| ลองเพิ่มฟิลด์เกินใน response ชั่วคราว | ⚠️ test **ยังผ่าน** (ดูข้อ 5) |
| เฉลย Exercise | ✅ ใส่ใน `api/` แล้วตามคำขอผู้เรียน (`-race -count=3` ใน docker ผ่าน) |
| integration test ของ postgres | ⏭️ ไม่ได้รัน (ไม่ได้ตั้ง `TEST_DATABASE_URL`) |
| เปิด `openapi.yaml` ใน Swagger UI (checkpoint W2) | ⏭️ ยังไม่ได้ทำ |

## 1. Learning Objectives

1. อธิบายได้ว่า contract test ต่างจาก unit test ของ handler อย่างไร
2. ใช้ spec ไฟล์เดียวเป็นแหล่งความจริงใน test
3. เขียน table-driven test ที่ครอบคลุมทั้งทางสำเร็จและทาง error
4. รู้ว่า contract test จับอะไร **ไม่ได้**

## 2. ปัญหา

ถ้าคุณเปลี่ยน tag `json:"price_satang"` ใน Go แล้วแก้ test ตาม ทุกอย่างเขียว แต่ `web/` (ที่ใช้ `as ProductPage` จากบทที่ 7) และ AI agent ที่อ่าน `openapi.yaml` จะพัง

- **Handler test:** โค้ดทำตามที่ *คนเขียน test* คิดไว้ไหม
- **Contract test:** โค้ดทำตามที่ *สัญญากับ client* ไว้ไหม

ฝั่ง Vue/React เทียบได้กับการมี zod schema ที่ตรวจ response จริง แต่ที่นี่ตรวจตอน test ฝั่ง server

## 3. รันก่อน

```bash
cd api
go test -count=1 -v -run 'OpenAPI' ./internal/httpapi/
```

## 4. อ่านโค้ด

[contract_test.go](../api/internal/httpapi/contract_test.go) มีสองส่วน

1. `TestOpenAPIDocumentIsValid` ตรวจว่าตัวเอกสารเป็น OpenAPI ที่ถูกต้อง
2. `TestResponsesMatchOpenAPI` ยิง request เข้า handler จริง (รวม middleware) แล้วให้ validator เทียบ status, `Content-Type` และ body กับ spec

จุดที่ควรสังเกต

- `httptest.NewRecorder()` ไม่เปิดพอร์ต `rec.Result()` คืน `*http.Response` ให้ validator ใช้
- ตรวจเฉพาะ **response** เพราะหลายกรณีตั้งใจส่ง request ผิด
- ใช้ `failingRepo` และ `blockingRepo` เดิมเพื่อบังคับให้เกิด 500 และ 503 นี่คือประโยชน์ของ Repository ที่เป็น interface
- เทียบ `rec.Code` กับ `want` ก่อน ไม่อย่างนั้น 404 ที่ผิดคาดอาจผ่าน schema ได้

### สิ่งที่ test เจอตั้งแต่รอบแรก

```
GET operation request response code '503' does not exist
GET operation request response code '500' does not exist
```

โค้ดตอบ 500 และ 503 มาตั้งแต่บทที่ 2 แต่ spec ไม่เคยประกาศ client ที่ generate จาก spec จึงไม่รู้ว่าต้อง retry เมื่อได้ 503 แก้โดยเพิ่มใน `openapi.yaml` (พฤติกรรมของ API ไม่เปลี่ยน)

**ทำไมไม่ใช้ `default:` ครอบทุก status:** test จะยอมรับ status อะไรก็ได้ที่เป็น Problem แล้วจับ status ใหม่ที่ลืมประกาศไม่ได้

### เรื่อง dependency

เพิ่ม `pb33f/libopenapi` และ `libopenapi-validator` (ใช้เฉพาะใน test)

- version ล่าสุดต้องใช้ Go 1.26 จึงปักที่ validator 0.14.0
- `go` directive ใน `go.mod` ขยับจาก 1.25.0 เป็น 1.25.7

`go get ...@latest` อาจเปลี่ยน `go` directive ให้เอง ตรวจ `git diff go.mod` ทุกครั้ง

## 5. สิ่งที่ contract test นี้จับไม่ได้

| ช่องว่าง | เหตุผล |
|---|---|
| ฟิลด์เกินใน response | JSON Schema อนุญาตฟิลด์อื่นโดยปริยาย ต้องใส่ `additionalProperties: false` ถึงจะห้าม |
| status ที่ spec มีแต่ไม่มีกรณีทดสอบ | validator ตรวจเฉพาะสิ่งที่เรายิง (ดู Exercise) |
| spec ประกาศข้อจำกัดของ request ไม่ตรงกับโค้ด เช่น `maxLength` | ตรวจแค่ response |
| ความหมายของค่า เช่น `in_stock` ต้องเท่ากับ `stock > 0` | schema ตรวจรูปร่าง ไม่ตรวจกฎธุรกิจ |
| 404/405 ของ path ที่ไม่มี | อยู่นอก spec |

**Security:** ฟิลด์เกินคือช่องที่ข้อมูลภายใน (เช่น ต้นทุน) หลุดออกไปโดย test ยังเขียว ตอนนี้การป้องกันคือ `productDTO` ที่เลือกฟิลด์เอง อย่า encode `catalog.Product` ตรง ๆ

ข้อแลกเปลี่ยนของ `additionalProperties: false` ใน response: จับการรั่วได้ แต่บอก client ว่าการเพิ่มฟิลด์ในอนาคตเป็นการผิดสัญญา

## 6. Common Mistakes

| ความผิดพลาด | อาการ |
|---|---|
| คัดลอก schema ไปไว้ใน test | สองชุดเพี้ยนจากกัน |
| ตรวจแค่ 200 | error response เปลี่ยนรูปโดยไม่รู้ตัว |
| แก้ spec ให้ตรงโค้ดทันทีที่ test ล้ม | ต้องถามก่อนว่าฝั่งไหนผิด |

## 7. Exercise — ทุก status ใน spec ต้องมี test

**โจทย์:** ให้ `TestResponsesMatchOpenAPI` ล้มเมื่อมี `METHOD path status` ใน `openapi.yaml` ที่ไม่มีกรณีไหนยิงถึง แล้วเพิ่มกรณีจนผ่าน

1. เขียนตัวตรวจก่อน รันให้เห็นรายการที่ขาด
2. เพิ่มกรณีทีละอัน

**คำใบ้**
- `doc.BuildV3Model()` ให้ model ที่วนดู path, operation และ status ได้
- `http.ServeMux.Handler(req)` บอกได้ว่า URL ตรงกับ pattern ไหน
- ระวัง: `failingRepo` override แค่ `Get` ถ้าเรียก `Search` จะ panic แล้วได้ 500 จาก `recoverer` คือผ่านด้วยเหตุผลที่ผิด
- ระวัง: ตั้ง timeout สั้นมากกับ `MemoryRepository` ไม่ได้การันตี 503 (ผมลอง 1ns แล้วยังได้ 200)

<details><summary>เฉลย</summary>

fake ตัวเดียวที่ควบคุมความล้มเหลวได้ (import `context`, `strconv` และ `internal/catalog` เพิ่ม):

```go
// stubRepo fails every call with whatever fail returns.
type stubRepo struct {
	catalog.Repository
	fail func(context.Context) error
}

func (s stubRepo) Get(ctx context.Context, _ string) (catalog.Product, error) {
	return catalog.Product{}, s.fail(ctx)
}
func (s stubRepo) Search(ctx context.Context, _ catalog.SearchParams) ([]catalog.Product, error) {
	return nil, s.fail(ctx)
}
func (s stubRepo) Save(ctx context.Context, _ catalog.Product) error { return s.fail(ctx) }
```

ก่อนตาราง:

```go
const valid = `{"name":"x","price_satang":1}`
down, _ := newHandler(stubRepo{fail: func(context.Context) error { return errors.New("down") }}, time.Second)
hang, _ := newHandler(stubRepo{fail: func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }}, 10*time.Millisecond)
covered := map[string]bool{}
routes := http.NewServeMux() // only used to turn a URL back into its path template
for _, p := range []string{"GET /healthz", "GET /products", "POST /products", "GET /products/{id}"} {
	routes.Handle(p, http.NotFoundHandler())
}
```

เพิ่มในตาราง:

```go
{"list with broken storage", down, "GET", "/products", "", "", 500},
{"create with broken storage", down, "POST", "/products", jsonType, valid, 500},
{"create too slow", hang, "POST", "/products", jsonType, valid, 503},
{"get too slow", hang, "GET", "/products/p1", "", "", 503},
```

หลัง `ServeHTTP`:

```go
_, pattern := routes.Handler(req)
covered[pattern+" "+strconv.Itoa(rec.Code)] = true
```

หลังลูป:

```go
spec, err := os.ReadFile("../../openapi.yaml")
if err != nil {
	t.Fatal(err)
}
doc, err := libopenapi.NewDocument(spec)
if err != nil {
	t.Fatal(err)
}
model, err := doc.BuildV3Model()
if err != nil {
	t.Fatal(err)
}
for path, item := range model.Model.Paths.PathItems.FromOldest() {
	for method, op := range item.GetOperations().FromOldest() {
		for code := range op.Responses.Codes.KeysFromOldest() {
			key := strings.ToUpper(method) + " " + path + " " + code
			if !covered[key] {
				t.Errorf("no test case for %s", key)
			}
		}
	}
}
```

ตัวตรวจนี้จะรายงานผิดถ้ารันเฉพาะ subtest เดียวด้วย `-run`
</details>

## 8. Knowledge Check

**1. เพิ่มฟิลด์ `cost` ใน `productDTO` test จะล้มไหม**
<details><summary>เฉลย</summary>ไม่ล้ม เพราะ schema ไม่ได้ตั้ง additionalProperties: false</details>

**2. ทำไม test อ่าน `../../openapi.yaml` ได้**
<details><summary>เฉลย</summary>go test ตั้ง working directory เป็นโฟลเดอร์ของแพ็กเกจที่ทดสอบ</details>

**3. test ล้มเพราะ spec กับโค้ดไม่ตรงกัน ควรแก้ฝั่งไหน**
<details><summary>เฉลย</summary>ฝั่งที่ผิดจากที่ตั้งใจสัญญาไว้ ถ้า client ใช้พฤติกรรมนั้นอยู่แล้ว การเปลี่ยนโค้ดอาจเป็น breaking change</details>

## 9. References

API ของ library ยืนยันจากการคอมไพล์และรันจริง **ไม่ได้เปิดอ่านเอกสารใน session นี้** อ่านต่อที่ https://github.com/pb33f/libopenapi-validator
