---
id: w1-02-context-and-http
phase: go-backend
week: 1
title: "context.Context และ net/http: จาก Service ไปเป็น REST API"
tier: must
estimated_hours: 4
prerequisites: [w1-01-go-fundamentals]
capstone_milestone: M1
outcome: "HTTP server ที่มี GET /healthz, GET /products, GET /products/{id} แปลง error เป็น 404/422/503/500 แบบ Problem Details, มี timeout, request ID, access log และปิดตัวแบบ graceful; go test -race ผ่านทั้งหมด"
tested_with: "go1.24.7 linux/amd64 (go.mod ตั้ง go 1.22)"
last_verified: 2026-12-03
---

# บทที่ 2 — `context.Context` และ `net/http`

บทที่ 1 ได้ `catalog.Service` ที่มีกฎธุรกิจครบแต่ยังไม่มีใครเรียกใช้จากภายนอก บทนี้ต่อ **REST adapter** เข้ากับ Service ตัวเดิมโดยไม่แก้กฎธุรกิจสักบรรทัด
ในสัปดาห์ที่ 5 MCP Server จะเสียบเข้ามาในจุดเดียวกัน Human และ Agent จึงใช้กฎชุดเดียวกัน

ผู้อ่านมีพื้นฐาน REST จาก DRF, Rails, NestJS และ .NET แล้ว บทนี้จึงไม่อธิบายว่า REST คืออะไร แต่เน้นว่า **Go ทำเรื่องเดียวกันต่างออกไปอย่างไร**

## 1. Learning Objectives

เมื่อจบบทนี้ คุณจะ:

1. อธิบายได้ว่า `context.Context` ทำอะไร (cancellation, deadline, request-scoped value) และทำไมจึงเป็น "สัญญาแบบร่วมมือ" ไม่ใช่การฆ่า goroutine
2. เขียน handler ด้วย `net/http` + `ServeMux` ของ Go 1.22 (method + `{wildcard}` ในตัว) โดยไม่ต้องใช้ framework
3. แปลง domain error เป็น HTTP status จาก **จุดเดียว** (`writeError`) และตอบ error ทุกแบบเป็น RFC 9457 Problem Details
4. เขียน middleware 4 ตัว (request ID, access log, panic recovery, timeout) และอธิบายได้ว่าทำไมลำดับสำคัญ
5. ตั้งค่า `http.Server` ให้ปลอดภัย (timeouts) และปิดตัวแบบ graceful เมื่อได้รับ SIGINT/SIGTERM
6. ทดสอบ handler ด้วย `httptest` รวมถึงกรณี timeout และ client ตัดการเชื่อมต่อ

## 2. Prerequisites

- จบบทที่ 1 และ `go test -race ./...` ผ่านในโฟลเดอร์ `marketplace/api`
- ติดตั้ง `curl` (ใช้ลองเรียก API)
- ใช้แค่ standard library ไม่ต้อง `go get` อะไร

## 3. Go ทำเรื่องเดียวกันต่างตรงไหน

| เรื่อง | Django/DRF | Rails | NestJS/Express | .NET | **Go** |
|---|---|---|---|---|---|
| Routing | `urls.py` | `routes.rb` | decorator `@Get()` | attribute `[HttpGet]` | `mux.HandleFunc("GET /products/{id}", h)` |
| Middleware | `get_response(request)` | Rack middleware | `next()` | `RequestDelegate next` | **ฟังก์ชันที่รับ handler คืน handler** |
| สิ่งที่ผูกกับ request | `request.user` ฯลฯ | `request.env` | `req.xxx` ที่เติมเอง | `HttpContext.Items` | **`r.Context()`** |
| ยกเลิกงานที่ค้าง | asyncio cancel | — | `AbortSignal` | **`CancellationToken`** | **`ctx.Done()`** |
| DI / ส่ง dependency | container | container | container | container | **struct + constructor** (`&handler{svc: svc}`) |
| Serialize | `Serializer` | `as_json` | DTO + class-transformer | DTO | **struct + json tag** |
| ปิดเซิร์ฟเวอร์ | gunicorn จัดการ | puma จัดการ | `app.close()` | `IHostApplicationLifetime` | **เขียนเอง** ด้วย `Shutdown` |

> คนมาจาก .NET: `context.Context` คือ `CancellationToken` ที่พกค่าได้และมี deadline ในตัว ส่วนทุก method ที่ทำงานช้าจะรับเป็นพารามิเตอร์แรก เหมือนที่ .NET ส่ง token ไปทุก `async` method

## 4. ภาพรวมที่จะสร้าง

```mermaid
flowchart LR
  C[Client<br/>Browser / Agent] --> RID[withRequestID]
  RID --> LOG[logging]
  LOG --> REC[recoverer]
  REC --> TO[withTimeout 5s]
  TO --> MUX[ServeMux<br/>routes]
  MUX --> H[handler<br/>listProducts / getProduct]
  H --> SVC[catalog.Service<br/>บทที่ 1 — ไม่แก้]
  SVC --> REPO[(Repository)]
```

```
marketplace/api/
├── cmd/api/main.go                  ← จุดเริ่มต้น: wiring, timeouts, graceful shutdown
│                                      (แทนที่ cmd/demo ของบทที่ 1 ซึ่งลบทิ้งแล้ว)
└── internal/
    ├── catalog/                     ← บทที่ 1 (แก้เล็กน้อย: repository เช็ค ctx.Err())
    └── httpapi/
        ├── handler.go               ← routes, handlers, DTO, error → HTTP mapping
        ├── problem.go               ← RFC 9457 Problem Details
        ├── middleware.go            ← request ID, log, recover, timeout
        └── handler_test.go          ← httptest
```

**กฎของ package นี้:** `httpapi` **ไม่มีกฎธุรกิจ** มันแปล HTTP → เรียก Service → แปลผลกลับเป็น HTTP เท่านั้น ถ้าเห็น `if price < 0` อยู่ใน handler แปลว่าวางผิดที่ (MCP Tool จะไม่ผ่าน handler ตัวนี้)

## 5. ทีละขั้น

### 5.1 `context.Context` — ต้องเข้าใจก่อนเขียน handler

Go รัน **1 goroutine ต่อ 1 request** ถ้า client ปิดแท็บไปแล้ว แต่ query ยังวิ่งอยู่ในฐานข้อมูล เราเสียทรัพยากรฟรี `context` คือกลไกบอกงานเหล่านั้นว่า "เลิกได้แล้ว"

```go
type Context interface {
	Done() <-chan struct{}  // ปิดเมื่อถูกยกเลิกหรือหมดเวลา
	Err() error             // nil | context.Canceled | context.DeadlineExceeded
	Deadline() (time.Time, bool)
	Value(key any) any
}
```

**สามหน้าที่:**

| หน้าที่ | วิธีสร้าง | ใช้ทำอะไรในบทนี้ |
|---|---|---|
| ยกเลิก | `context.WithCancel` และ net/http ทำให้เองเมื่อ client ตัดการเชื่อมต่อ | หยุด query เมื่อไม่มีคนรอผล |
| กำหนดเวลา | `context.WithTimeout(parent, 5*time.Second)` | ไม่ให้ request ค้างเกิน 5 วินาที |
| พกค่า | `context.WithValue(parent, key, v)` | request ID |

**ctx เป็นต้นไม้:** ctx ลูกถูกยกเลิกเมื่อ ctx แม่ถูกยกเลิก request ของเรามี ctx สามชั้นซ้อนกัน

```mermaid
flowchart TD
  A["r.Context()<br/>net/http สร้าง — ยกเลิกเมื่อ client ตัดการเชื่อมต่อ"] --> B["+ WithValue(request ID)<br/>withRequestID"]
  B --> C["+ WithTimeout(5s)<br/>withTimeout"]
  C --> D["handler → Service → Repository"]
```

**ข้อควรจำที่สุดของบท: ctx เป็นสัญญาแบบร่วมมือ**

ctx ไม่ได้ "ฆ่า" อะไร มันแค่ปิดช่อง `Done()` และตั้ง `Err()` ถ้าโค้ดข้างล่างไม่ดู ก็ไม่เกิดอะไรขึ้น นี่คือสาเหตุที่ในบทนี้เราไปเพิ่มบรรทัดนี้ใน `MemoryRepository`:

```go
func (r *MemoryRepository) Get(ctx context.Context, id string) (Product, error) {
	if err := ctx.Err(); err != nil { // ← ถ้าไม่มี timeout ไม่มีผลกับ repository นี้เลย
		return Product{}, err
	}
	...
```

ตอนใช้ PostgreSQL (บทที่ 3) driver จะดู ctx ให้เองและส่งคำสั่งยกเลิกไปที่ฐานข้อมูล แต่ถ้าเขียนลูปคำนวณหนัก ๆ เอง ต้องเช็ค `ctx.Err()` เอง

**กฎการใช้ 5 ข้อ (จาก package doc ของ `context`):**

1. ส่ง ctx เป็นพารามิเตอร์**แรก** ชื่อ `ctx`
2. **ห้ามเก็บ ctx ไว้ใน struct** ส่งต่อกันเป็นอาร์กิวเมนต์ (ctx ผูกกับ request เดียว struct มักอายุยาวกว่า)
3. หลัง `WithTimeout` / `WithCancel` ต้อง **`defer cancel()`** เสมอ ไม่เช่นนั้นตัวจับเวลารั่วจนกว่าจะหมดเวลา (`go vet` เตือนให้)
4. key ของ `WithValue` ต้องเป็น **unexported type** ไม่ใช่ string
5. `Value` ใช้กับข้อมูลที่ผูกกับ request เท่านั้น (request ID, ตัวตนผู้เรียก) **ห้ามใช้ส่งพารามิเตอร์ธุรกิจ** เพราะ type ไม่ถูกตรวจตอน compile และมองไม่เห็นจาก signature

### 5.2 Handler และ Routing (Go 1.22)

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /healthz", h.health)
mux.HandleFunc("GET /products", h.listProducts)
mux.HandleFunc("GET /products/{id}", h.getProduct)
```

- Go 1.22 เพิ่ม **method** และ **`{wildcard}`** ใน pattern ของ `ServeMux` แล้ว จึงไม่จำเป็นต้องใช้ router ภายนอกสำหรับโปรเจกต์นี้ (เหตุผลที่อาจใช้ในภายหลัง: group route, middleware ต่อกลุ่ม — เรายังไม่ต้องการ)
- อ่านค่า wildcard ด้วย `r.PathValue("id")`
- handler คือ `func(w http.ResponseWriter, r *http.Request)` **ไม่มี return value** ต่างจาก DRF/Rails ที่ return response ใน Go คุณ**เขียนลง `w`** แล้ว `return`

> ⚠️ ลำดับบังคับของ `ResponseWriter`: **ตั้ง header → `WriteHeader(status)` → `Write(body)`** หลัง `WriteHeader` หรือ `Write` ครั้งแรก การตั้ง header จะ**ไม่มีผล** และการเรียก `WriteHeader` ซ้ำจะได้ log `superfluous response.WriteHeader call` นี่คือเหตุผลที่ `writeJSON` encode ให้เสร็จก่อนแตะ `w`

**DTO แยกจาก domain type:**

```go
type productDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceSatang int64  `json:"price_satang"`
	Stock       int    `json:"stock"`
	InStock     bool   `json:"in_stock"`
}
```

- `catalog.Product` ไม่มี json tag โดยตั้งใจ ถ้า encode ตรง ๆ การเปลี่ยนชื่อฟิลด์ภายในจะ**พังสัญญากับ client โดยไม่รู้ตัว**
- ชื่อ `price_satang` บอกหน่วยในชื่อ ผู้ใช้และ Agent ภายนอกจะไม่เข้าใจผิดว่า `189000` คือบาท
- list ตอบเป็น `{"items":[...]}` ไม่ใช่ array เปล่า เพื่อเพิ่ม `next_cursor` ภายหลังได้โดยไม่พัง client เดิม
- `make([]productDTO, 0, n)` ไม่ใช่ `var items []productDTO` ด้วยเหตุผลเดียวกับบทที่ 1 (JSON `[]` ไม่ใช่ `null`)

### 5.3 แปลง error เป็น HTTP จากจุดเดียว

ในบทที่ 1 เราวาง sentinel และ custom error ไว้แล้ว บทนี้คือตอนที่มันได้ใช้จริง:

```go
func (h *handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *catalog.ValidationError
	switch {
	case errors.As(err, &ve):                        // → 422 พร้อมรายการฟิลด์
	case errors.Is(err, catalog.ErrNotFound):        // → 404
	case errors.Is(err, context.DeadlineExceeded):   // → 503 (log เป็น warn)
	case errors.Is(err, context.Canceled):           // client ไปแล้ว → ไม่เขียนอะไร
	default:                                         // → 500 + log error จริง
	}
}
```

| Error | Status | หมายเหตุ |
|---|---|---|
| `*ValidationError` | **422** | ส่งรูปแบบถูก แต่ผิดกฎธุรกิจ |
| ค่า `in_stock=maybe` | **400** | อ่านไม่ออกเลย (ตัดสินใน handler ก่อนถึง Service) |
| `ErrNotFound` | 404 | |
| `DeadlineExceeded` | 503 | ฝั่งเราช้าไป ให้ client ลองใหม่ได้ |
| `Canceled` | ไม่ตอบ | ไม่มีคนฟังแล้ว |
| อย่างอื่น | **500** | **ข้อความจริงไปที่ log เท่านั้น** |

**ทำไมต้องมีจุดเดียว:** ถ้าแต่ละ handler `switch` เอง วันหนึ่งจะมี handler ตัวหนึ่งลืมเคส `ErrNotFound` แล้วตอบ 500 ใน W3 เมื่อ Cart และ Order มาถึง คุณเพิ่ม `case` ที่นี่ที่เดียว

**ลำดับของ `case` สำคัญ:** `errors.As` / `errors.Is` ไล่ดูทุกชั้นของ wrap ดังนั้นเคสเฉพาะต้องมาก่อน `default` เสมอ

**Problem Details (RFC 9457)** — มาตรฐานรูปแบบ error ของ HTTP API (เป็นฉบับที่มาแทน RFC 7807):

```json
{
  "type": "about:blank",
  "title": "Unprocessable Entity",
  "status": 422,
  "detail": "the request is well-formed but breaks validation rules",
  "errors": [{"field": "query", "message": "must be at most 100 characters"}],
  "request_id": "9575ceb10187747f"
}
```

- `Content-Type: application/problem+json`
- `type`, `title`, `status`, `detail` เป็นฟิลด์มาตรฐาน; `errors` และ `request_id` เป็น **extension member** ที่มาตรฐานอนุญาต
- เหตุที่คุ้ม: Agent ภายนอกอ่านผิดพลาดได้ด้วย parser เดียวทุก endpoint และ `request_id` ทำให้ผู้ใช้แจ้งปัญหาแล้วเราเปิด log หาเจอทันที

### 5.4 Middleware — ฟังก์ชันที่ห่อ handler

```go
type middleware func(http.Handler) http.Handler
```

ไม่มี `next()` ไม่มี decorator มีแค่ฟังก์ชันที่รับ handler แล้วคืน handler ตัวใหม่ที่ห่อมันไว้ (เหมือน decorator ของ Python เขียนด้วยมือ):

```go
func withTimeout(d time.Duration) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx)) // ส่ง request ที่มี ctx ใหม่ลงไป
		})
	}
}
```

`r.WithContext(ctx)` คืน **สำเนา** ของ request ที่ใช้ ctx ใหม่ (request เดิมไม่ถูกแก้)

**ลำดับ (ตัวแรก = ชั้นนอกสุด):**

```go
return chain(mux,
	withRequestID,   // 1. สร้าง ID ก่อนทุกอย่าง
	logging(logger), // 2. อยู่นอก recoverer เพื่อ log panic ที่กลายเป็น 500 ได้
	recoverer(logger),
	withTimeout(requestTimeout),
)
```

| ตัว | ทำอะไร | จุดที่ต้องระวัง |
|---|---|---|
| `withRequestID` | สร้าง ID สุ่ม 8 ไบต์ ใส่ใน ctx และ header `X-Request-ID` | **ไม่รับ ID จาก client** เพราะผู้โจมตีใส่ข้อความปลอมลง log ได้ (log injection) — มี test ยืนยัน |
| `logging` | บันทึก method, path, status, ระยะเวลา, request_id | log **เฉพาะ path ไม่ใช่ query string** เพราะ query อาจมี token หรือข้อมูลส่วนตัว; ต้องห่อ `ResponseWriter` ด้วย `statusRecorder` เพื่อรู้ status |
| `recoverer` | จับ `panic` → 500 + log stack | ต้อง panic ซ้ำถ้าเป็น `http.ErrAbortHandler` (net/http ใช้ panic ตัวนี้โดยตั้งใจ) ข้อความ panic **ไม่ถูกส่งให้ client** |
| `withTimeout` | ใส่ deadline ให้ทุก request | `defer cancel()`; ได้ผลเฉพาะเมื่อโค้ดข้างล่างดู ctx |

**`statusRecorder` และ embedding:** struct นี้ฝัง `http.ResponseWriter` ไว้ จึงได้ method ทั้งหมดมาฟรี เราเขียนทับแค่ `WriteHeader` และ `Write` นี่คือ "composition แทน inheritance" ที่บทที่ 1 พูดถึง ส่วน `Unwrap()` ทำให้ `http.ResponseController` (Go 1.20+) ใช้ Flush/deadline ผ่านตัวห่อได้ ซึ่งสัปดาห์ที่ 4 จะต้องใช้กับ SSE

### 5.5 `main.go` — server ที่ปลอดภัยและปิดตัวสวย

```go
srv := &http.Server{
	Addr:              *addr,
	Handler:           httpapi.NewHandler(svc, logger, 5*time.Second),
	ReadHeaderTimeout: 5 * time.Second,
	ReadTimeout:       10 * time.Second,
	WriteTimeout:      15 * time.Second,
	IdleTimeout:       60 * time.Second,
}
```

**`http.Server{}` ค่าเริ่มต้นไม่มี timeout เลย** (และ `http.ListenAndServe(addr, h)` ทางลัดก็เช่นกัน) client ที่ส่ง header ช้า ๆ ทีละไบต์ (Slowloris) สามารถถือ connection ไว้ไม่จำกัด เมื่อมีมากพอ server ก็ใช้งานไม่ได้ ตัวเลขข้างบนเป็นค่าเริ่มต้นที่สมเหตุสมผล

timeout 2 ชั้นนี้ทำงานต่างกัน:

| ชั้น | ตัดอะไร | ตัวอย่างที่ตัด |
|---|---|---|
| `http.Server` timeouts | **connection** (การรับ-ส่งไบต์) | client ช้า, client ค้าง |
| `withTimeout` (context) | **งานใน handler** | query ช้า, เรียก API อื่นช้า |

**Graceful shutdown:**

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()

serveErr := make(chan error, 1)
go func() { serveErr <- srv.ListenAndServe() }()

select {
case err := <-serveErr:
	return err        // เริ่มไม่ได้ เช่น port ถูกใช้
case <-ctx.Done():    // ได้รับ Ctrl+C / SIGTERM
}

shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
return srv.Shutdown(shutdownCtx)
```

อ่านเพิ่มจากบทที่ 1 เพียง 2 อย่าง:

- `go f()` รันฟังก์ชันพร้อมกันใน goroutine ใหม่ (เบามาก ไม่ใช่ OS thread) บทเรียนเรื่อง goroutine เชิงลึกอยู่ใน Should ของ Roadmap
- `chan` คือท่อส่งค่าระหว่าง goroutine; `select` รอท่อหลายอันพร้อมกันแล้วทำอันที่มาก่อน

**ทำไมต้อง graceful:** Docker/Kubernetes ส่ง SIGTERM ตอนหยุดหรืออัปเดตคอนเทนเนอร์ `Shutdown` หยุดรับ connection ใหม่แต่รอ request ที่กำลังทำอยู่ให้จบ (สูงสุด 10 วินาที) ถ้าไม่ทำ request ที่ค้างอยู่ เช่น การสั่งซื้อ จะขาดกลางทาง สำคัญมากเมื่อถึงระบบ Order

**ทำไมแยก `run()` ออกจาก `main()`:** `os.Exit` และ `log.Fatal` **ไม่รัน `defer`** ถ้า logic อยู่ใน `main` ที่เรียก `os.Exit` ตรง ๆ `stop()` และ `cancel()` จะไม่ถูกเรียก

### 5.6 ทดสอบด้วย `httptest`

```go
func get(h http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}
```

ไม่ต้องเปิด port: เรียก handler ตรง ๆ แล้วอ่านผลจาก `rec` ทดสอบ **handler ตัวเต็มพร้อม middleware** (`NewHandler`) ไม่ใช่เฉพาะ handler เดี่ยว ๆ

มี 4 test ที่ควรอ่านโค้ดจริง เพราะแสดงเทคนิคที่ใช้ซ้ำได้ทั้งโปรเจกต์:

**① Error ภายในต้องไม่รั่ว** — เอา repository ที่ตอบ error หน้าตาน่ากลัวมาทดสอบ:

```go
type failingRepo struct {
	catalog.Repository // ฝัง interface: ได้ครบทุก method, เขียนทับเฉพาะตัวที่ต้องการ
	err error
}
func (f failingRepo) Get(ctx context.Context, id string) (catalog.Product, error) {
	return catalog.Product{}, f.err
}
```

แล้ว assert สองอย่าง: response **ไม่มี** `password` / IP และ log **มี** (ต้องมีทั้งคู่ ไม่งั้นตอน debug จะมืด)

**② Timeout** — `blockingRepo.Search` รอจน `ctx.Done()` เหมือน query ที่ค้าง ตั้ง timeout 50ms แล้วต้องได้ 503 ภายใน 1 วินาที และ repository ต้องเห็น `DeadlineExceeded`

**③ Client ตัดการเชื่อมต่อ** — เปิด `httptest.NewServer` จริง ให้ client ใช้ ctx ที่หมดเวลาใน 100ms ขณะที่ server timeout ตั้งไว้ 10 วินาที (เพื่อให้ **client เป็นตัวยกเลิก**) แล้วตรวจว่า repository ฝั่ง server เห็น `context.Canceled` นี่คือหลักฐานว่า net/http ส่งการยกเลิกผ่าน Service ลงไปถึง Repository โดยเราไม่ต้องเขียนโค้ดเพิ่ม

**④ Panic** — handler ที่ `panic("kaboom: internal detail")` ต้องได้ 500, ข้อความ `kaboom` ไม่อยู่ใน response แต่อยู่ใน log พร้อม `"status":500`

รันทั้งหมด:

```bash
gofmt -l .                   # ไม่มี output = ถูกต้อง
go vet ./...
go test -race -count=1 ./...
go run ./cmd/api             # เปิดที่ :8080 (ใช้ -addr 127.0.0.1:8099 เปลี่ยน port ได้)
```

ทดสอบ test ที่พึ่งเวลา (③ และ ②) ซ้ำ 30 รอบภายใต้ `-race` แล้วผ่านทุกรอบ: `go test -race -count=30 -run 'TestRequestTimeout|TestClientDisconnect' ./internal/httpapi/`

## 6. ผลที่ต้องได้ (รันจริง บน go1.24.7)

```
$ curl -si 'localhost:8080/products?in_stock=true'
HTTP/1.1 200 OK
Content-Type: application/json
X-Request-Id: 37e25f49ffdb57a6

{"items":[{"id":"p1","name":"Wireless Headphones","description":"Bluetooth, noise cancelling","price_satang":189000,"stock":5,"in_stock":true},{"id":"p3","name":"USB-C Charger","description":"65W fast charging","price_satang":99000,"stock":12,"in_stock":true}]}

$ curl -si localhost:8080/products/nope
HTTP/1.1 404 Not Found
Content-Type: application/problem+json
X-Request-Id: b28dc16efcfb0667

{"type":"about:blank","title":"Not Found","status":404,"detail":"product not found","request_id":"b28dc16efcfb0667"}

$ curl -si "localhost:8080/products?q=$(printf 'a%.0s' $(seq 101))"
HTTP/1.1 422 Unprocessable Entity
{"type":"about:blank","title":"Unprocessable Entity","status":422,"detail":"the request is well-formed but breaks validation rules","errors":[{"field":"query","message":"must be at most 100 characters"}],"request_id":"9575ceb10187747f"}
```

Access log (JSON ต่อบรรทัด — ค่า request_id ตรงกับที่ client ได้รับ) และผลของ Ctrl+C:

```
{"level":"INFO","msg":"listening","addr":"127.0.0.1:8099"}
{"level":"INFO","msg":"request","method":"GET","path":"/products","status":200,"duration_ms":0,"request_id":"37e25f49ffdb57a6"}
{"level":"INFO","msg":"request","method":"GET","path":"/products/nope","status":404,"duration_ms":0,"request_id":"b28dc16efcfb0667"}
{"level":"INFO","msg":"shutting down"}
{"level":"INFO","msg":"stopped"}
```

> ชื่อ header ที่ Go ส่งเป็น `X-Request-Id` (Go ปรับตัวพิมพ์ให้เป็นรูปแบบมาตรฐาน) HTTP header ไม่สนตัวพิมพ์ใหญ่-เล็ก

**ช่องว่างที่รู้อยู่แล้ว (ตรวจพบตอนรันจริง):** path ที่ไม่มี route (`/nothing` → 404) และ method ผิด (`POST /products` → 405 พร้อม `Allow: GET, HEAD`) ถูกตอบโดย `ServeMux` เองเป็น `text/plain` **ไม่ใช่ Problem Details** ซึ่งขัดกับกฎ "error ทุกแบบรูปแบบเดียว" นี่คือ Exercise ข้างล่าง

## 7. Common Mistakes

| ความผิดพลาด | อาการ | วิธีที่ถูก |
|---|---|---|
| ลืม `defer cancel()` หลัง `WithTimeout` | timer รั่ว; `go vet` เตือน `lostcancel` | `defer cancel()` ทันทีที่สร้าง |
| ตั้ง timeout ใน ctx แต่โค้ดข้างล่างไม่ดู ctx | timeout ไม่มีผล งานยังวิ่งต่อ | ส่ง ctx ต่อและเช็ค `ctx.Err()` ในงานที่ช้า |
| เก็บ `ctx` ไว้ใน struct | ใช้ ctx ของ request เก่า ยกเลิกผิดตัว | ส่งเป็นพารามิเตอร์แรกทุกครั้ง |
| ใช้ `string` เป็น key ของ `WithValue` | ชนกับ package อื่นโดยไม่รู้ตัว | `type ctxKey struct{}` (unexported) |
| ใช้ `ctx.Value` ส่งพารามิเตอร์ธุรกิจ | type ไม่ถูกตรวจ มองไม่เห็นจาก signature | ส่งเป็นอาร์กิวเมนต์ปกติ |
| `http.ListenAndServe(addr, h)` ใน production | ไม่มี timeout → Slowloris | สร้าง `http.Server` พร้อม 4 timeout |
| `WriteHeader` หลัง `Write` (หรือตั้ง header หลัง `WriteHeader`) | status ยังเป็น 200 / header หาย / log `superfluous` | ลำดับ: header → status → body; encode ก่อนเขียน |
| ส่ง `err.Error()` ของ error ภายในให้ client | รั่ว SQL, hostname, path | log ข้อความจริง ตอบข้อความทั่วไป |
| เทียบ `err == context.DeadlineExceeded` หลัง wrap | เข้า `default` → 500 | `errors.Is` |
| `log.Fatal` / `os.Exit` ใน `main` ที่มี `defer` | `defer` ไม่ทำงาน | แยก `run() error` |
| อ่าน `r.URL.Query()` ซ้ำหลายครั้งใน handler | parse ซ้ำโดยไม่จำเป็น | เก็บเป็นตัวแปรครั้งเดียว (`q := r.URL.Query()`) เมื่ออ่านหลายค่า |
| ลืมว่า `ServeMux` ตอบ 404/405 เป็น text เอง | error สองรูปแบบในระบบเดียว | ดู Exercise |

## 8. Security Considerations

- **Server timeouts** ป้องกัน Slowloris และ connection ค้าง (§5.5)
- **ข้อความ error ภายในไม่ออกนอกระบบ** แต่ log ครบ พร้อม request ID สำหรับสืบสวน
- **Request ID สร้างเอง** ไม่เชื่อ header ของ client (log injection) — Agent ภายนอกที่ส่ง `X-Request-ID` แปลก ๆ มาก็ไม่กระทบ log ของเรา
- **ไม่ log query string**: เมื่อมี Agent Token หรือข้อมูลลูกค้าในอนาคต จะไม่หลุดเข้าไฟล์ log
- **Panic ไม่ทำให้ process ตาย** และไม่เปิดเผย stack ให้ client
- **ยังไม่มี** (จงอย่าเข้าใจว่าปลอดภัยแล้ว): Authentication/Authorization (W3, W5), จำกัดขนาด request body (`http.MaxBytesReader` — จะใส่ตอนมี `POST` ใน W2), Rate limiting, CORS, HTTPS (ปกติให้ reverse proxy ทำ) รายการเหล่านี้อยู่ใน Roadmap แล้ว

## 9. Exercise — Problem Details สำหรับ 404/405

เป้าหมาย: ทำให้**ทุก** response ที่ไม่ใช่ 2xx เป็น `application/problem+json`

1. เขียน test ก่อน (ให้ล้มเหลวก่อนแก้): `GET /nothing` ต้องได้ 404 + `application/problem+json`; `DELETE /products` ต้องได้ 405 + `application/problem+json` + header `Allow: GET, HEAD, POST` (ก่อนบทที่ 4 คือ `GET, HEAD`); `GET /products/p1` ยังต้องได้ 200
2. สร้าง `internal/httpapi/fallback.go` ที่มี `withProblemFallback(mux *http.ServeMux) http.Handler` แล้วเปลี่ยน `chain(mux, ...)` เป็น `chain(withProblemFallback(mux), ...)`
3. ใบ้: `mux.Handler(r)` คืน `(handler, pattern)` และ **pattern เป็นค่าว่างเมื่อไม่มี route ที่ตรง** ส่วนการแยก 404 กับ 405 ลองถาม mux ซ้ำโดยเปลี่ยน method ของ request สำเนา (`r.Clone`)

**Expected Result**

```bash
$ go test -race -count=1 ./...
ok  	github.com/yourname/marketplace/api/internal/httpapi	1.2s
$ curl -si localhost:8080/nothing | head -3
HTTP/1.1 404 Not Found
Content-Type: application/problem+json
```

<details>
<summary>เฉลย (ลองทำเองก่อน — ทดสอบแล้วผ่าน go vet และ go test -race)</summary>

`fallback.go`:

```go
package httpapi

import (
	"net/http"
	"strings"
)

func withProblemFallback(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		// ไม่มี route ตรง: path นี้มีอยู่ภายใต้ method อื่นหรือไม่?
		var allowed []string
		for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodPost,
			http.MethodPut, http.MethodPatch, http.MethodDelete} {
			probe := r.Clone(r.Context())
			probe.Method = m
			if _, p := mux.Handler(probe); p != "" {
				allowed = append(allowed, m)
			}
		}
		if len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			writeProblem(w, r, http.StatusMethodNotAllowed, "method not allowed for this path", nil)
			return
		}
		writeProblem(w, r, http.StatusNotFound, "no such route", nil)
	})
}
```

Test:

```go
func TestUnknownRouteAndWrongMethodUseProblemDetails(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)

	rec := get(h, "/nothing")
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("unknown path: status %d, Content-Type %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/products", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	if got := rec.Header().Get("Allow"); got != "GET, HEAD, POST" {
		t.Errorf("Allow = %q, want %q", got, "GET, HEAD, POST")
	}
	if rec := get(h, "/products/p1"); rec.Code != http.StatusOK {
		t.Errorf("GET /products/p1 = %d", rec.Code)
	}
}
```

**ทำไมเลือกวิธีนี้:** ไม่ต้องดัก response ของ mux แล้วแก้ทีหลัง (ซึ่งต้องห่อ `ResponseWriter` และเดาจากข้อความ) แต่ถาม mux ล่วงหน้าว่า "มี route ตรงไหม" แล้วตัดสินใจเอง ข้อจำกัด: เช็คเฉพาะ 6 method ที่ใช้บ่อย ถ้าเพิ่ม `OPTIONS` (CORS) ใน W3 ต้องเพิ่มในลิสต์นี้

</details>

## 10. Knowledge Check

**1. ตั้ง `withTimeout(50ms)` แล้ว handler ยังใช้เวลา 3 วินาที โดยไม่มี error ใด ๆ สาเหตุที่เป็นไปได้มากที่สุดคืออะไร**
- A. `ServeMux` ไม่รองรับ context
- B. โค้ดที่ช้าไม่ได้ดู `ctx.Done()` / `ctx.Err()` และไม่ได้ส่ง ctx ต่อให้ผู้ที่ดู
- C. ต้องใช้ `WriteTimeout` แทน
- D. `defer cancel()` ถูกเรียกเร็วเกินไป

<details><summary>เฉลย</summary>B — context เป็นสัญญาแบบร่วมมือ มันแค่ส่งสัญญาณ ไม่ได้ฆ่า goroutine โค้ดที่ไม่ดู ctx จะทำงานต่อจนจบ</details>

**2. ถูกหรือผิด: การเก็บ `ctx` ไว้ในฟิลด์ของ struct (เช่น `type Service struct { ctx context.Context }`) เป็นแนวปฏิบัติที่ดี เพราะไม่ต้องส่งเป็นพารามิเตอร์ทุก method**

<details><summary>เฉลย</summary>ผิด — ctx ผูกกับ request เดียว แต่ struct อย่าง Service อยู่ตลอดอายุของโปรเจกต์ จะใช้ ctx ของ request แรกกับทุก request หรือไม่ก็ถูกยกเลิกไปแล้ว ให้ส่งเป็นพารามิเตอร์แรกเสมอ</details>

**3. ทำไม `statusRecorder` ถึงเขียน `WriteHeader` และ `Write` ทับ แต่ไม่ต้องเขียน method อื่นของ `ResponseWriter` เลย**
- A. Go สร้างให้อัตโนมัติจากชื่อ
- B. มันฝัง `http.ResponseWriter` ไว้ method ที่ไม่เขียนทับจึงถูกส่งต่อให้ตัวที่ฝังโดยอัตโนมัติ
- C. `ResponseWriter` มี method แค่สองตัว
- D. ใช้ reflection

<details><summary>เฉลย</summary>B — struct embedding คือ composition ของ Go ที่ใช้แทน inheritance (เทคนิคเดียวกับ <code>failingRepo</code> ใน test)</details>

**4. เมื่อ client ปิดแท็บระหว่างที่ server กำลังรัน query ช้า เกิดอะไรขึ้นกับ `r.Context()` และเราต้องเขียนโค้ดอะไรเพิ่มเพื่อรับรู้**

<details><summary>เฉลย</summary>net/http ยกเลิก <code>r.Context()</code> เอง (<code>Err()</code> = <code>context.Canceled</code>) เมื่อตรวจพบว่า connection ปิด ไม่ต้องเขียนโค้ดตรวจจับ ขอแค่ส่ง ctx ลงไปให้ถึงชั้นที่ทำงานช้าและชั้นนั้นดู ctx (TestClientDisconnectCancelsContext พิสูจน์แล้ว)</details>

**5. `GET /products?in_stock=maybe` ได้ 400 แต่ `GET /products?q=<101 ตัวอักษร>` ได้ 422 ทำไมจึงต่างกัน**

<details><summary>เฉลย</summary>400 = request อ่านไม่ออก (ค่าไม่ใช่ boolean แปลงไม่ได้ ตัดสินในชั้น HTTP) ส่วน 422 = อ่านออกและรูปแบบถูก แต่ผิดกฎธุรกิจที่ Service บังคับ (query ยาวเกิน) การแยกนี้ทำให้ชั้น HTTP ไม่ต้องรู้กฎธุรกิจ และ MCP Tool ที่เรียก Service ตรงก็ได้กฎเดียวกัน</details>

**6. ทำไมต้องแยก logic ไปไว้ใน `run() error` แทนที่จะเขียนทั้งหมดใน `main()` แล้วเรียก `os.Exit(1)` ตอน error**

<details><summary>เฉลย</summary><code>os.Exit</code> (และ <code>log.Fatal</code>) จบโปรเจกต์ทันทีโดย<b>ไม่รัน defer</b> ถ้า logic อยู่ใน main ที่เรียก os.Exit ตรง ๆ <code>stop()</code> และ <code>cancel()</code> จะไม่ถูกเรียก การแยก <code>run()</code> ทำให้ defer ทำงานครบก่อนที่ main จะเป็นฝ่าย exit</details>

## 11. References

| แหล่ง | หมายเหตุ | ตรวจเมื่อ |
|---|---|---|
| [Package context](https://pkg.go.dev/context) | กฎการใช้ 5 ข้อมาจากหน้านี้ | 2026-12-03 |
| [Go Concurrency Patterns: Context](https://go.dev/blog/context) | ที่มาและเหตุผลของ context | 2026-12-03 |
| [Routing Enhancements for Go 1.22](https://go.dev/blog/routing-enhancements) | pattern แบบ method + wildcard, `PathValue` | 2026-12-03 |
| [Package net/http — Server, Shutdown](https://pkg.go.dev/net/http#Server) | ฟิลด์ timeout และพฤติกรรม `Shutdown` | 2026-12-03 |
| [Package os/signal — NotifyContext](https://pkg.go.dev/os/signal#NotifyContext) | | 2026-12-03 |
| [Package log/slog](https://pkg.go.dev/log/slog) | structured logging (Go 1.21+) | 2026-12-03 |
| [RFC 9457 — Problem Details for HTTP APIs](https://www.rfc-editor.org/rfc/rfc9457) | มาแทน RFC 7807 | 2026-12-03 |
| [Package net/http/httptest](https://pkg.go.dev/net/http/httptest) | | 2026-12-03 |

> คุณสมบัติที่ใช้ต้องการ Go เวอร์ชันขั้นต่ำ: `ServeMux` แบบ method + wildcard และ `PathValue` = **1.22**, `slog` = 1.21, `http.ResponseController` = 1.20, `signal.NotifyContext` = 1.16 โมดูลตั้ง `go 1.22` จึงถูกต้อง เวอร์ชัน stable ล่าสุดของ Go **ต้องตรวจสอบ**ที่ go.dev/dl

---

**บทถัดไป:** บทที่ 3 — PostgreSQL กับ `pgx` และ `sqlc`: เขียน `PostgresRepository` ที่เป็นไปตาม `catalog.Repository` และแทน `MemoryRepository` ใน `main.go` โดยไม่แก้ Service หรือ handler (จุดที่บทที่ 1 วางไว้) พร้อม migration และ integration test กับ Postgres จริง
