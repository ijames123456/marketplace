---
id: w1-01-go-fundamentals
phase: go-backend
week: 1
title: "Go สำหรับคนที่เขียน DRF / Rails / NestJS / .NET มาแล้ว"
tier: must
estimated_hours: 3.5
prerequisites: []
capstone_milestone: M1
outcome: "แพ็กเกจ catalog ที่มี Product, Repository interface, Service และ test ผ่านทั้งหมดด้วย go test -race"
tested_with: "go1.24.7 linux/amd64 (go.mod ตั้ง go 1.22)"
last_verified: 2026-12-01
---

# บทที่ 1 — Go สำหรับคนที่เขียน Backend ภาษาอื่นมาแล้ว

บทนี้ไม่สอน `for` หรือ `if` แต่เน้นสิ่งที่ **Go คิดต่าง** จาก Python, Ruby, TypeScript และ C# ซึ่งเป็นจุดที่คนย้ายมาเขียน Go มักสะดุด
โค้ดทุกบรรทัดในบทนี้คือจุดเริ่มต้นของ Capstone (Marketplace API) ไม่ใช่โค้ดฝึกที่เขียนแล้วทิ้ง

## 1. Learning Objectives

เมื่อจบบทนี้ คุณจะ:

1. สร้าง Go module และจัด package ได้ รวมถึงอธิบายได้ว่า `internal/` ป้องกันอะไร
2. เขียน struct และ method พร้อมเลือกได้ว่าเมื่อไหร่ใช้ value receiver และเมื่อไหร่ใช้ pointer receiver
3. **อธิบายได้ว่า interface ของ Go ต่างจาก C# อย่างไร** (เป็นเกณฑ์ผ่านของ W1 ใน Roadmap) และกำหนด interface ฝั่งผู้ใช้งาน
4. คืนค่า error 3 แบบ (sentinel, wrapped, custom type) และตรวจด้วย `errors.Is` / `errors.As`
5. เขียน table-driven test และรัน `go test -race` ให้ผ่าน

## 2. Prerequisites

- ติดตั้ง Go 1.22 ขึ้นไป (`go version`) — บทนี้ทดสอบกับ go1.24.7 ส่วนเวอร์ชัน stable ล่าสุดต้องตรวจสอบที่ go.dev/dl
- Editor ที่มี gopls (เช่น VS Code + Go extension)
- ไม่ต้องมีพื้นฐาน Go มาก่อน

## 3. Go คิดต่างตรงไหน (เทียบกับภาษาที่คุณรู้)

| เรื่อง | Django/DRF | Rails | NestJS | .NET | **Go** |
|---|---|---|---|---|---|
| หน่วยของโค้ด | app / module | gem / class | module / class | assembly / namespace | **package = 1 โฟลเดอร์** |
| Dependency manifest | requirements / pyproject | Gemfile | package.json | .csproj | **go.mod** |
| Class | `class` | `class` | `class` | `class` | **ไม่มี** — ใช้ struct + method |
| Inheritance | มี | มี | มี | มี | **ไม่มี** — ใช้ composition (embedding) |
| Interface | duck typing / ABC | duck typing | `implements` (เช็คตอน compile) | `: IFoo` ต้องประกาศ | **เป็นไปตามอัตโนมัติ** ถ้ามี method ครบ (เช็คตอน compile) |
| Error | `raise` / `try` | `raise` / `rescue` | `throw` / `try` | `throw` / `try` | **error เป็นค่าที่ return** |
| Public / Private | `_ชื่อ` (แค่ธรรมเนียม) | `private` | `private` | `public` / `private` | **อักษรตัวแรก**: `Product` = export, `product` = ภายใน package |
| DI | ไม่ค่อยใช้ | ไม่ค่อยใช้ | DI container | DI container | **ส่ง dependency ผ่าน constructor เอง** |
| Test runner | pytest | RSpec / minitest | Jest | xUnit | **`go test`** มีในตัว |

> สามแถวที่สำคัญที่สุดคือ **Interface, Error และ Public/Private** สามเรื่องนี้กินเวลาส่วนใหญ่ของบท

## 4. ภาพรวมโค้ดที่จะสร้าง

```mermaid
flowchart LR
  REST[REST Handler<br/>บทที่ 2] --> SVC[catalog.Service<br/>Business Rules]
  MCP[MCP Tool<br/>สัปดาห์ที่ 5] --> SVC
  SVC -->|ใช้ผ่าน interface| REPO[(catalog.Repository)]
  MEM[MemoryRepository<br/>บทนี้] -.เป็นไปตาม.-> REPO
  PG[PostgresRepository<br/>บทที่ 3] -.เป็นไปตาม.-> REPO
```

ทั้ง Human (ผ่าน REST) และ Agent (ผ่าน MCP) จะเรียก `Service` ตัวเดียวกัน กฎธุรกิจ เช่น "ราคาต้องมากกว่า 0" จึงอยู่ที่เดียว นี่คือ Architecture Rule ข้อแรกของ Capstone

โครงสร้างไฟล์:

```
marketplace/api/
├── go.mod
├── cmd/demo/main.go              ← โปรแกรมทดลอง (บทที่ 2 จะเปลี่ยนเป็น HTTP server)
└── internal/catalog/
    ├── product.go                ← struct, method, validation
    ├── errors.go                 ← sentinel + custom error
    ├── repository.go             ← interface
    ├── memory.go                 ← implementation แบบ in-memory
    ├── service.go                ← use cases
    └── service_test.go           ← tests
```

## 5. ทีละขั้น

### 5.1 Module และ Package

```bash
mkdir -p marketplace/api && cd marketplace/api
go mod init github.com/yourname/marketplace/api
```

- **Module** คือหน่วยที่มีเวอร์ชัน (1 `go.mod`) ส่วน **package** คือ 1 โฟลเดอร์ ทุกไฟล์ในโฟลเดอร์เดียวกันต้องประกาศ `package` ชื่อเดียวกันและมองเห็นของกันและกันหมด
- Import path = module path + โฟลเดอร์ เช่น `github.com/yourname/marketplace/api/internal/catalog`
- **`internal/`** เป็นกฎของ compiler ไม่ใช่แค่ธรรมเนียม: โค้ดนอก `marketplace/api/` import package ใน `internal/` ไม่ได้ จึงเปลี่ยนโค้ดในนี้ได้โดยไม่ต้องกลัวคนอื่นพัง
- `cmd/<ชื่อ>/main.go` คือธรรมเนียมสำหรับ executable (`package main` + `func main()`)

> **ไม่ต้องเลียนแบบโครงสร้างของ Rails หรือ NestJS** (`controllers/`, `models/`, `services/`) ใน Go ให้จัด package ตาม **domain** (`catalog`, `cart`, `order`) ไม่ใช่ตาม layer

### 5.2 Struct, Method และ Receiver

`product.go`:

```go
// Money is an amount in satang (1 baht = 100 satang).
type Money int64

type Product struct {
	ID          string
	Name        string
	Description string
	Price       Money
	Stock       int
}

func (p Product) InStock() bool {
	return p.Stock > 0
}
```

- `type Money int64` สร้าง **type ใหม่** ไม่ใช่แค่ alias ถ้าส่ง `int64` ธรรมดาเข้าที่ที่ต้องการ `Money` compiler จะฟ้อง จึงกันการเอา "จำนวนชิ้น" ไปบวกกับ "ราคา" ได้ เก็บเงินเป็น**สตางค์แบบจำนวนเต็ม** เพราะ float ปัดเศษผิด (`0.1 + 0.2 != 0.3`)
- `func (p Product) InStock()` คือ method ส่วน `(p Product)` คือ **receiver** ทำหน้าที่เหมือน `self` / `this` แต่ต้องเขียนเอง
- **Value receiver** `(p Product)` ได้สำเนาของ struct เหมาะกับ method ที่แค่อ่านค่า
- **Pointer receiver** `(r *MemoryRepository)` ได้ตัวจริง ใช้เมื่อ method ต้องแก้ค่า, struct ใหญ่ หรือมีฟิลด์ที่ห้ามคัดลอก เช่น `sync.Mutex`
- กฎง่าย ๆ: ถ้ามี method ตัวไหนของ type นั้นต้องเป็น pointer receiver ให้ใช้ pointer receiver ทุกตัวเพื่อความสม่ำเสมอ

**Zero value:** ใน Go ทุกตัวแปรมีค่าเริ่มต้นเสมอ (`""`, `0`, `false`, `nil`) `Product{}` จึงใช้ได้ทันทีโดยไม่มี `null` แฝง ส่วน `nil` เกิดได้เฉพาะ pointer, slice, map, channel, func และ interface

### 5.3 Interface — ต่างจาก C# ตรงไหน

`repository.go`:

```go
type Repository interface {
	Get(ctx context.Context, id string) (Product, error)
	Search(ctx context.Context, query string) ([]Product, error)
	Save(ctx context.Context, p Product) error
}
```

`memory.go` **ไม่มีคำว่า implements**:

```go
type MemoryRepository struct {
	mu       sync.RWMutex
	products map[string]Product
}

// Compile-time check
var _ Repository = (*MemoryRepository)(nil)

func (r *MemoryRepository) Get(ctx context.Context, id string) (Product, error) { ... }
// Search, Save ...
```

**ความต่างจาก C# ที่ต้องอธิบายให้ได้:**

| | C# | Go |
|---|---|---|
| ประกาศว่าเป็นไปตาม interface | ต้องเขียน `class Repo : IRepository` | ไม่ต้องเขียน มี method ครบก็เป็นไปตามเอง (implicit / structural) |
| ใครเป็นเจ้าของ interface | ส่วนใหญ่อยู่คู่กับ implementation | **อยู่กับผู้ใช้งาน** (consumer) ในที่นี้คือ `catalog` ที่ต้องการ repository |
| ขนาดที่นิยม | ใหญ่ เช่น `IRepository<T>` ที่มีหลาย method | **เล็ก** 1–3 method (`io.Reader` มี method เดียว) |
| ผลต่อการออกแบบ | ต้องวางแผน interface ล่วงหน้า | เขียน struct ก่อน แล้วค่อยแยก interface เมื่อมีผู้ใช้ตัวที่ 2 (เช่น test หรือ Postgres) |

ทำไม `var _ Repository = (*MemoryRepository)(nil)`? เพราะการเป็นไปตาม interface เกิดแบบเงียบ ถ้าวันหนึ่งเปลี่ยน signature ของ `Search` แล้วลืมแก้ `MemoryRepository` บรรทัดนี้จะทำให้ build พังทันทีตรงจุดนี้ แทนที่จะไปพังที่อื่นแบบงง ๆ

**เทียบกับ Python:** คล้าย duck typing แต่ตรวจตอน compile ไม่ใช่ตอน runtime ใกล้เคียง `typing.Protocol` มากกว่า ABC

### 5.4 Error เป็นค่า — ไม่มี try/catch

ฟังก์ชันที่อาจล้มเหลวจะ return `error` เป็นค่าสุดท้าย และผู้เรียกต้องตรวจเองทุกครั้ง:

```go
p, err := s.repo.Get(ctx, id)
if err != nil {
	return Product{}, fmt.Errorf("get product %q: %w", id, err)
}
```

ดูยาวกว่า `try` แต่ทุกจุดที่ล้มเหลวได้จะ**มองเห็นในโค้ด** ไม่มี exception ที่กระโดดข้ามหลายชั้นโดยไม่รู้ตัว

**Error 3 แบบที่ใช้ในโปรเจกต์นี้:**

**① Sentinel error** — ค่าคงที่สำหรับเปรียบเทียบ (`errors.go`):

```go
var ErrNotFound = errors.New("product not found")
```

**② Wrapping ด้วย `%w`** — เพิ่ม context แต่ยังรักษา error เดิมไว้ข้างใน:

```go
return Product{}, fmt.Errorf("get product %q: %w", id, err)
// ข้อความ: get product "nope": product not found
```

ผู้เรียกตรวจด้วย `errors.Is` ซึ่งไล่ดูทุกชั้นของการ wrap:

```go
if errors.Is(err, catalog.ErrNotFound) { /* → HTTP 404 ในบทที่ 2 */ }
```

> ⚠️ `err == ErrNotFound` จะเป็น **false** หลัง wrap แล้ว จึงต้องใช้ `errors.Is` เสมอ
> ⚠️ `%v` แทน `%w` ข้อความจะเหมือนกันทุกตัวอักษร แต่ `errors.Is` จะหาไม่เจอ

**③ Custom error type** — เมื่อผู้เรียกต้องการข้อมูลมากกว่า "ใช่หรือไม่ใช่":

```go
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string { ... }
```

`*ValidationError` มี method `Error() string` จึงเป็นไปตาม interface `error` ที่มีมาในภาษาโดยอัตโนมัติ (interface แบบ implicit อีกครั้ง) ผู้เรียกดึงข้อมูลออกมาด้วย `errors.As`:

```go
var ve *catalog.ValidationError
if errors.As(err, &ve) {
	for _, f := range ve.Fields { ... } // → HTTP 422 พร้อมรายการฟิลด์ในบทที่ 2
}
```

| ต้องการรู้ว่า | ใช้ | เทียบกับ |
|---|---|---|
| "เป็น error ตัวนี้ไหม" | `errors.Is(err, ErrNotFound)` | `except NotFound:` |
| "เป็น error ชนิดนี้ไหม และขอข้อมูลข้างใน" | `errors.As(err, &ve)` | `except ValidationError as ve:` |

**`panic`** มีอยู่ แต่ใช้เฉพาะกรณี "โปรแกรมผิด" เช่น index เกิน ห้ามใช้แทน exception สำหรับ error ทางธุรกิจ

### 5.5 Service — รวมทุกอย่างเข้าด้วยกัน

`service.go` (ตัดมาบางส่วน):

```go
type Service struct {
	repo Repository // ขึ้นกับ interface ไม่ใช่ MemoryRepository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) SearchProducts(ctx context.Context, query string, inStockOnly bool) ([]Product, error) {
	if len(query) > 100 {
		return nil, &ValidationError{Fields: []FieldError{{Field: "query", Message: "must be at most 100 characters"}}}
	}
	all, err := s.repo.Search(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search products: %w", err)
	}
	// ... กรองสินค้าที่หมด
}
```

- `NewService(repo)` คือ **constructor injection แบบไม่มี framework** เทียบได้กับ DI container ของ NestJS/.NET แต่เขียนเองใน `main.go` บรรทัดเดียว
- `ctx context.Context` เป็นพารามิเตอร์แรกตามธรรมเนียม Go ใช้ส่งต่อ timeout และการยกเลิก request **บทที่ 2 อธิบายเต็ม** ตอนนี้แค่ส่งต่อไปก่อน
- ทำไมจำกัดความยาว query? เพราะ Agent ภายนอกจะส่ง query มาเอง และ **ห้ามเชื่อ input จาก LLM โดยไม่ validate** (กฎจาก Prompt 09) เราจึงเริ่มทำตั้งแต่บทแรก

### 5.6 Table-driven Test

`service_test.go` (ตัดมาบางส่วน):

```go
func TestSearchProducts(t *testing.T) {
	svc := newTestService()
	ctx := context.Background()

	tests := []struct {
		name        string
		query       string
		inStockOnly bool
		wantIDs     []string
	}{
		{"empty query returns all", "", false, []string{"p1", "p2", "p3"}},
		{"matches name case-insensitively", "HEADPHONES", false, []string{"p1"}},
		{"in-stock filter removes p2", "", true, []string{"p1", "p3"}},
		{"no match returns empty, not nil", "laptop", false, []string{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := svc.SearchProducts(ctx, tc.query, tc.inStockOnly)
			// ... ตรวจผล
		})
	}
}
```

- ไฟล์ test ลงท้ายด้วย `_test.go` และอยู่ package เดียวกัน จึงเข้าถึงของที่ไม่ export ได้
- **Table-driven** คือ idiom หลักของ Go: เพิ่ม case ใหม่ได้ด้วยการเพิ่ม 1 บรรทัด เทียบได้กับ `@pytest.mark.parametrize`
- `t.Run` สร้าง subtest จึงรันเฉพาะ case ได้: `go test -run 'TestSearchProducts/in-stock' ./...`
- `t.Fatalf` หยุด subtest นั้นทันที ส่วน `t.Errorf` บันทึกว่าล้มเหลวแล้วทำต่อ

รันทั้งหมด:

```bash
gofmt -l .           # ไม่มี output = format ถูกแล้ว
go vet ./...         # static analysis ที่มาพร้อม Go
go test -race ./...  # -race ตรวจ data race ระหว่าง goroutine
go run ./cmd/demo
```

**ผลที่ต้องได้:**

```
ok  	github.com/yourname/marketplace/api/internal/catalog	1.0s
p1  Wireless Headphones   ฿1890.00  stock=5
not found -> get product "p999": product not found
invalid name: must not be empty
invalid price: must be greater than 0
```

> ไฟล์เต็มทุกไฟล์อยู่ในโฟลเดอร์ `marketplace/api/` ที่มาพร้อมบทเรียนนี้ คัดลอกไปรันได้ทันที (ใช้แค่ standard library จึงไม่ต้อง `go get` อะไร)

## 6. Common Mistakes

| ความผิดพลาด | อาการ | วิธีที่ถูก |
|---|---|---|
| เทียบ error ด้วย `==` หลัง wrap | 404 กลายเป็น 500 | `errors.Is(err, ErrNotFound)` |
| ใช้ `%v` แทน `%w` | ข้อความเหมือนเดิมทุกตัวอักษร แต่ `errors.Is` หาไม่เจอ | wrap ด้วย `%w` |
| ไม่สนใจ error ด้วย `_` | bug เงียบ ข้อมูลเสีย | ตรวจทุก error หรือเขียนเหตุผลที่ไม่ตรวจไว้ใน comment |
| return `*ValidationError` ที่เป็น nil ในรูป `error` | `err != nil` เป็น **true** ทั้งที่ไม่มี error (interface ถือ type ไว้แต่ value เป็น nil) | ถ้าไม่มี error ให้ `return nil` ตรง ๆ ดูได้จาก `Validate()` |
| คืน `nil` slice เมื่อไม่พบข้อมูล | JSON ได้ `null` แทน `[]` แล้ว Frontend/Agent พัง | `result := []Product{}` หรือ `make([]Product, 0)` |
| พึ่งลำดับของ map | test ผ่านบ้างไม่ผ่านบ้าง | sort ก่อนคืนค่า (Go สุ่มลำดับ map โดยตั้งใจ) |
| สร้าง interface ใหญ่ไว้ข้าง implementation แบบ C# | ผูกกันแน่น mock ยาก | interface เล็ก วางไว้ฝั่งผู้ใช้ |
| ใช้ float เก็บเงิน | ยอดรวมคลาดเคลื่อนเป็นสตางค์ | `int64` หน่วยสตางค์ |
| map ที่ไม่มี mutex ถูกเรียกจากหลาย request | `fatal error: concurrent map writes` | `sync.RWMutex` (และ `go test -race` จะจับให้) |

## 7. Security Considerations

- **Validate ที่ Service ไม่ใช่แค่ที่ Handler** เพราะ MCP Tool ในสัปดาห์ที่ 5 จะเรียก Service ตรงโดยไม่ผ่าน REST Handler
- **ข้อความ error ภายในห้ามรั่วไปถึงผู้ใช้** `get product "x": ...` เหมาะกับ log แต่ HTTP response ควรมีแค่ "not found" บทที่ 2 จะแปลง error → response อย่างปลอดภัย
- **จำกัดขนาด input** (query ≤ 100 ตัวอักษร) ลด DoS และลดพื้นที่สำหรับ Prompt Injection ที่ Agent อาจส่งต่อมา

## 8. Exercise — `ReserveStock`

เพิ่มความสามารถจองสต็อก (ใช้ต่อในเรื่อง Cart สัปดาห์ที่ 3):

1. สร้าง `internal/catalog/reserve.go` ที่มี
   - sentinel `ErrInsufficientStock`
   - `func (s *Service) ReserveStock(ctx context.Context, id string, qty int) (Product, error)`
2. กฎ:
   - `qty <= 0` → `*ValidationError` ที่ฟิลด์ `qty`
   - ไม่พบสินค้า → error ที่ `errors.Is(err, ErrNotFound)` เป็น true
   - สต็อกไม่พอ → error ที่ `errors.Is(err, ErrInsufficientStock)` เป็น true และข้อความบอกจำนวนที่ขอกับจำนวนที่มี
   - สำเร็จ → ลดสต็อก บันทึก และคืน Product ที่อัปเดตแล้ว
3. เขียน table-driven test ใน `reserve_test.go` อย่างน้อย 5 case: จองปกติ, จองพอดีสต็อก, เกินสต็อก, ไม่พบสินค้า, qty = 0
4. **คำถามคิดต่อ** (ไม่ต้องเขียนโค้ด): ถ้ามี 2 request จองชิ้นสุดท้ายพร้อมกัน โค้ดของคุณมีปัญหาอะไร (ใบ้: ระหว่าง `Get` กับ `Save`)

**Expected Result**

```bash
$ go test -race ./...
ok  	github.com/yourname/marketplace/api/internal/catalog	1.0s
```

<details>
<summary>เฉลย (ลองทำเองก่อน — ทดสอบแล้วผ่าน go vet และ go test -race)</summary>

```go
package catalog

import (
	"context"
	"errors"
	"fmt"
)

var ErrInsufficientStock = errors.New("insufficient stock")

func (s *Service) ReserveStock(ctx context.Context, id string, qty int) (Product, error) {
	if qty <= 0 {
		return Product{}, &ValidationError{Fields: []FieldError{{Field: "qty", Message: "must be greater than 0"}}}
	}
	p, err := s.repo.Get(ctx, id)
	if err != nil {
		return Product{}, fmt.Errorf("reserve %q: %w", id, err)
	}
	if p.Stock < qty {
		return Product{}, fmt.Errorf("reserve %d of %q (have %d): %w", qty, id, p.Stock, ErrInsufficientStock)
	}
	p.Stock -= qty
	if err := s.repo.Save(ctx, p); err != nil {
		return Product{}, fmt.Errorf("reserve %q: %w", id, err)
	}
	return p, nil
}
```

```go
func TestReserveStock(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name      string
		id        string
		qty       int
		wantStock int
		wantErr   error
		wantValid bool
	}{
		{"reserves and decrements", "p1", 2, 3, nil, false},
		{"exact remaining stock", "p1", 5, 0, nil, false},
		{"too many", "p1", 6, 0, ErrInsufficientStock, false},
		{"unknown product", "zzz", 1, 0, ErrNotFound, false},
		{"zero qty", "p1", 0, 0, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := newTestService() // state ใหม่ทุก case
			p, err := svc.ReserveStock(ctx, tc.id, tc.qty)
			switch {
			case tc.wantValid:
				var ve *ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("want *ValidationError, got %v", err)
				}
			case tc.wantErr != nil:
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("want %v, got %v", tc.wantErr, err)
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if p.Stock != tc.wantStock {
					t.Errorf("Stock = %d, want %d", p.Stock, tc.wantStock)
				}
			}
		})
	}
}
```

**คำตอบข้อ 4:** เกิด race แบบ *check-then-act* ทั้งสอง request `Get` ได้ Stock = 1 พร้อมกัน ผ่านการตรวจทั้งคู่ แล้ว `Save` Stock = 0 ทั้งคู่ ผลคือขายเกินไป 1 ชิ้น mutex ใน repository ป้องกันแค่ทีละ method ไม่ครอบคลุมทั้งลำดับ Get → Save
สัปดาห์ที่ 3 จะแก้ด้วย database transaction (`UPDATE ... SET stock = stock - $1 WHERE id = $2 AND stock >= $1`) และเป็นเกณฑ์ผ่านของ W3 ด้วย

</details>

## 9. Knowledge Check

**1. `MemoryRepository` เป็นไปตาม `Repository` ได้อย่างไร**
- A. เขียน `type MemoryRepository struct implements Repository`
- B. มี method ครบตาม signature ของ interface
- C. ลงทะเบียนใน `init()`
- D. ใช้ struct embedding

<details><summary>เฉลย</summary>B — interface ของ Go เป็นแบบ implicit บรรทัด <code>var _ Repository = ...</code> ใช้แค่ตรวจตอน compile ไม่ได้ทำให้เป็นไปตาม interface</details>

**2. `err` ถูกสร้างด้วย `fmt.Errorf("load: %w", ErrNotFound)` นิพจน์ใดเป็น true**
- A. `err == ErrNotFound`
- B. `errors.Is(err, ErrNotFound)`
- C. ทั้ง A และ B
- D. ไม่มีข้อใดเป็น true

<details><summary>เฉลย</summary>B — หลัง wrap แล้ว err เป็นค่าใหม่ ต้องใช้ <code>errors.Is</code> ซึ่งไล่ดู error ที่ถูก wrap ไว้ทุกชั้น</details>

**3. ถูกหรือผิด: Go แนะนำให้วาง interface ไว้ใน package เดียวกับ struct ที่ implement มัน**

<details><summary>เฉลย</summary>ผิด — Go นิยมวาง interface ไว้ฝั่ง <b>ผู้ใช้งาน</b> (consumer) และให้มีขนาดเล็ก ในบทนี้ <code>Repository</code> อยู่ใน <code>catalog</code> ซึ่งเป็นผู้ใช้</details>

**4. ควรใช้ `errors.As` แทน `errors.Is` เมื่อไหร่**

<details><summary>เฉลย</summary>เมื่อต้องการ <b>ข้อมูลภายใน</b> ของ error ชนิดนั้น เช่น รายการฟิลด์ใน <code>*ValidationError</code> เพื่อสร้าง HTTP 422 ส่วน <code>errors.Is</code> ตอบได้แค่ว่าเป็น error ตัวนั้นหรือไม่</details>

**5. ทำไม `SearchProducts` จึงคืน `[]Product{}` แทน `nil` เมื่อไม่พบสินค้า**

<details><summary>เฉลย</summary>เมื่อแปลงเป็น JSON แล้ว nil slice จะกลายเป็น <code>null</code> ส่วน slice ว่างจะเป็น <code>[]</code> Frontend และ Agent ภายนอกจะได้รูปแบบข้อมูลเดียวกันเสมอ ไม่ต้องจัดการ null เป็นกรณีพิเศษ</details>

## 10. References

| แหล่ง | หมายเหตุ | ตรวจเมื่อ |
|---|---|---|
| [A Tour of Go](https://go.dev/tour/) | ทบทวน syntax ถ้าต้องการ (ข้ามได้) | 2026-12-01 |
| [Effective Go](https://go.dev/doc/effective_go) | idiom: naming, interface, error | 2026-12-01 |
| [Go Modules Reference](https://go.dev/ref/mod) | go.mod, กฎของ `internal/` | 2026-12-01 |
| [Working with Errors in Go 1.13](https://go.dev/blog/go1.13-errors) | ที่มาของ `%w`, `errors.Is/As` | 2026-12-01 |
| [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) | ธรรมเนียมเรื่อง receiver และ interface | 2026-12-01 |
| [Package `testing`](https://pkg.go.dev/testing) | `t.Run`, subtests | 2026-12-01 |

> โค้ดในบทนี้ทดสอบด้วย go1.24.7 ส่วนเวอร์ชัน stable ล่าสุดของ Go **ต้องตรวจสอบ** ที่ [go.dev/dl](https://go.dev/dl/) ก่อนติดตั้ง ทุก API ที่ใช้มีตั้งแต่ Go 1.13 และ go.mod ตั้งไว้ที่ 1.22

---

**บทถัดไป:** บทที่ 2 — `context.Context` และ `net/http`: เปลี่ยน `cmd/demo` เป็น HTTP server ที่มี `GET /products` และ `GET /products/{id}` พร้อมแปลง error → HTTP status (404 / 422 / 500)
