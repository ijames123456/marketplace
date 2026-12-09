---
id: w5-19-mcp-readonly-server
phase: mcp
week: 5
title: "MCP Server แบบอ่านอย่างเดียวด้วย Go"
tier: must
estimated_hours: 5
prerequisites: [w4-16-tool-calling, w1-02-context-and-http]
capstone_milestone: M2
outcome: "อธิบาย Host/Client/Server และ Tools/Resources/Prompts ได้; รัน MCP server แบบ stateless ที่เรียก catalog.Service ตัวเดียวกับ REST; ข้อมูลไม่ถูกต้องได้ tool error ไม่ใช่ protocol error; ฟังเฉพาะ loopback"
tested_with: "Go 1.27.4 (go.mod 1.25.7) · modelcontextprotocol/go-sdk v1.9.1 · curl · MCP Inspector และ LLM client จริง: ไม่ได้ทดสอบ"
last_verified: 2026-12-09
---

# บทที่ 19 — MCP Server แบบอ่านอย่างเดียวด้วย Go

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| gofmt, `go vet`, golangci-lint v2.15.0 (0 issues), `go test -count=1 ./...` | ✅ |
| `govulncheck`: ไม่พบช่องโหว่ในโค้ดที่เรียกใช้ (มี 3 รายการใน `x/crypto` ที่ติดมาแต่เดิม ไม่ได้เรียก) | ✅ |
| curl กับ server จริง (memory store): `tools/list`, ค้นหา, `limit=500` → `isError`, GET → 405, `Host` แปลก → 403, `-mcp-addr 0.0.0.0:…` ถูกปฏิเสธ | ✅ |
| อ่านซอร์ส SDK v1.9.1 (`streamable.go`: Stateless, localhost protection) | ✅ |
| `go test -race` (เครื่องนี้ไม่มี gcc ต้องใช้ docker) | ⏭️ ไม่ได้รัน |
| integration test ของ postgres, `-store postgres` กับ MCP | ⏭️ ไม่ได้รัน |
| MCP Inspector และ MCP client จริง (Claude Desktop ฯลฯ) | ⏭️ ไม่ได้ทดสอบ: **ยังไม่รู้ว่า client ตัวไหนพูด spec 2026-07-28 ได้** |
| CI บน GitHub Actions | ⏭️ ยังไม่ได้ push |

## 1. Learning Objectives

- อธิบายว่า MCP แก้ปัญหาอะไรที่ tool calling ของบทที่ 16 แก้ไม่ได้
- แยก Host / Client / Server และ Tools / Resources / Prompts
- เข้าใจ "stateless core" ของ spec 2026-07-28 และผลต่อการ deploy
- เขียน adapter ที่แปลง tool call เป็นการเรียก `catalog.Service` โดยไม่มีกฎธุรกิจของตัวเอง
- แยก tool error (model อ่านและแก้ได้) ออกจาก protocol error
- ปกป้อง server ที่ยังไม่มี login: loopback, DNS rebinding, `ReadOnlyHint` ไม่ใช่สิทธิ์

## 2. ปัญหา

ในบทที่ 16 tool ของ assistant (`search_products`, `get_product`) เขียนเป็น Python และผูกกับ `agent/` ตัวเดียว ถ้าจะให้ Claude Desktop, IDE หรือ agent ของคนอื่นค้นสินค้าของเรา ต้องเขียน tool ใหม่ให้ทุกที่ **MCP (Model Context Protocol)** คือมาตรฐานกลาง: เขียน server หนึ่งตัว แล้ว host ไหนที่พูด MCP ก็ใช้ได้

## 3. Host, Client, Server

| บทบาท | คือ | ตัวอย่าง |
|---|---|---|
| **Host** | แอปที่ผู้ใช้เปิด และมี model | Claude Desktop, IDE, `agent/` ของเรา |
| **Client** | ตัวเชื่อมต่อใน host หนึ่งตัวต่อ server หนึ่งตัว | โค้ดใน host |
| **Server** | โปรแกรมที่เปิด tool/ข้อมูลให้ | `internal/mcpapi` |

เทียบกับ Vue: server ก็เหมือน component ที่เผยแพร่ด้วย props/emits ที่ตกลงกันไว้ แอป Vue ไหนก็ mount ได้โดยไม่ต้องรู้ข้างใน MCP คือ "สัญญา props/emits" ของ tool

## 4. Tools, Resources, Prompts

| อย่าง | คือ | เทียบกับ Vue | ในบทนี้ |
|---|---|---|---|
| **Tool** | action ที่ model ขอให้เรียก | method ที่ emit ได้ | ✅ 3 ตัว |
| **Resource** | ข้อมูลให้อ่าน (URI) | getter ของ store | ไม่ทำ |
| **Prompt** | แม่แบบข้อความที่ผู้ใช้เลือก | slot / template | ไม่ทำ |

ตัดสินใจเรื่องเดียว: tool ให้ **model** เป็นคนตัดสินใจเรียก resource/prompt ให้ **host หรือผู้ใช้** เลือก ต้องการให้ model ค้นหาเอง จึงใช้ tool

## 5. Spec 2026-07-28: stateless core

spec รุ่นเก่าเริ่มด้วย `initialize` แล้วได้ session id ที่ server ต้องจำ ปัญหา: ถ้ามี server สองเครื่องหลัง load balancer คำขอที่สองอาจไปเครื่องที่ไม่รู้จัก session

รุ่นใหม่ไม่ต้องมี session: **ทุก POST เป็นคำขอที่สมบูรณ์ในตัวเอง** ใครตอบก็ได้ SDK เปิดโหมดนี้ด้วย `StreamableHTTPOptions{Stateless: true}` ผลที่เห็นจริงด้วย curl: ยิง `tools/list` ได้เลยโดยไม่ต้อง `initialize`, และ `GET`/`DELETE` ตอบ 405 (ไม่มี session ให้ต่อหรือปิด)

> บทเรียนและตัวอย่างบนเว็บจำนวนมากยังเป็น spec เก่า (มี `initialize`, `Mcp-Session-Id`) อย่าลอกมาตรง ๆ

## 6. ที่อยู่ของโค้ด (layer boundary)

```
internal/mcpapi/   server.go  tools.go  errors.go
internal/cursor/   Encode / Decode        ← ย้ายมาจาก httpapi/products
cmd/api/main.go    flag -mcp-addr
```

- `mcpapi` import แค่ `catalog`, `cursor` และ SDK ไม่ import `httpapi`, `postgres` หรือ Repository ตามตาราง layer ใน CONTEXT.md
- **ทำไมต้องย้าย cursor**: เดิม `encodeCursor` เป็นฟังก์ชัน private ของ `httpapi/products` ถ้าก๊อปไปไว้ใน MCP จะมี cursor สองแบบที่ drift ออกจากกัน (และ MCP import `httpapi` ไม่ได้) จึงแยกเป็นแพ็กเกจเล็ก `internal/cursor` ที่ทั้งสอง adapter ใช้ พร้อม test เดิม
- **ทำไมเป็น flag ใน `cmd/api` ไม่ใช่โปรแกรมแยก**: ใช้ `*catalog.Service` ตัวเดียวกับ REST จึงเห็นข้อมูลชุดเดียวกัน (รวม memory store) พิสูจน์ "ลอจิกชุดเดียว" ตามตัวอักษร ข้อเสีย: ล้มพร้อมกัน, ไม่มีนโยบาย resource แยก

รัน:

```
go run ./cmd/api -mcp-addr 127.0.0.1:8081
```

## 7. Tool ที่ได้

| Tool | input | output |
|---|---|---|
| `search_products` | `query`, `in_stock_only`, `min_price_satang`, `max_price_satang`, `limit`, `cursor` | `{items, next_cursor}` |
| `list_in_stock_products` (Exercise) | `limit`, `cursor` | เหมือนกัน |
| `get_product` | `id` | สินค้า 1 ชิ้น |

- ทุก tool มี `ReadOnlyHint: true` และ `OpenWorldHint: false` (ถ้าไม่ตั้ง spec ถือว่า "เปิด" คือติดต่อโลกภายนอกได้ แต่แคตตาล็อกของเราเป็นโลกปิด)
- **panic ใน handler**: SDK รัน handler ใน goroutine ของตัวเอง นอก `recover` ต่อคำขอของ `net/http` panic ที่ไม่ถูกจับจะทำให้ **ทั้ง process ตาย รวมถึง REST** (ผู้ตรวจอ่านซอร์ส SDK v1.9.1 ไม่พบ `recover()`) `recoverTool` จึงจับ, log, และตอบข้อความคงที่ (`TestPanicInAToolIsRecovered`)
- **ไม่ส่ง `description`** ของสินค้า: เป็นข้อความที่ผู้ขายเขียนเอง จึงเป็นที่ซ่อนคำสั่งให้ model ได้ (prompt injection; ตัดสินใจเหมือนบทที่ 16)
- ราคาเป็นสตางค์ (`*_satang`) เท่านั้น ไม่รับบาท: แปลงสกุลเงินเป็นหน้าที่ของ host/model ไม่ใช่ของ server
- `0` ของราคา = ไม่มีขอบเขต เพราะ `catalog.Service` ตีความอย่างนั้นอยู่แล้ว (adapter ไม่เพิ่มกฎ)

## 8. ตรวจ input สามชั้น

1. **SDK**: สร้าง JSON Schema จาก struct (`searchArgs`) ด้วย tag `json`/`jsonschema` แล้วปฏิเสธชนิดผิด (เช่น `"limit": "ten"`) ก่อนถึงโค้ดเรา; `additionalProperties: false`
2. **adapter**: แปลงรูป เช่น ถอด `cursor` ที่เป็น base64url
3. **`catalog.Service`**: กฎธุรกิจทั้งหมด (query ≤ 100 ตัวอักษร, limit 1–100, ช่วงราคา)

adapter **ไม่ก๊อปกฎ** จากชั้น 3 (`TestBadInputIsAToolErrorAndMakesNoQuery` ใช้ repository ที่นับการเรียก `Search` เพื่อพิสูจน์ว่า input ผิดไม่ถึงฐานข้อมูล)

## 9. Tool error กับ protocol error

| | tool error | protocol error |
|---|---|---|
| รูป | ผลลัพธ์ปกติที่มี `isError: true` + ข้อความ | JSON-RPC `error` |
| model เห็นไหม | **เห็น** และแก้คำขอเองได้ | ไม่เห็น (host จัดการ) |
| ใช้กับ | input ผิดกฎ, **ไม่ผ่าน schema** (SDK ตอบ `isError` พร้อมข้อความ `validating "arguments": …`), ไม่พบสินค้า, ล้มภายใน | JSON พัง, method ไม่มี |

ตัวอย่างจริงของ `limit=500`:

```json
{"result":{"content":[{"type":"text","text":"validation failed: limit must be between 1 and 100"}],"isError":true}}
```

`errors.go` (`toolError`) คืนข้อความจริงเฉพาะ `*ValidationError`, `ErrNotFound` และ cursor เสีย ส่วนที่เหลือทั้งหมดเป็นข้อความคงที่ `internal error: try again later` และเขียนของจริงลง log (`TestInternalErrorsAreFixedTextAndLogged` ใช้ repository ที่ล้มด้วยข้อความ `relation "products" does not exist` แล้วตรวจว่าไม่รั่วออก client) ตรงกับกฎ "ห้ามส่งข้อความ error ภายในให้ client"

## 10. ความปลอดภัยเมื่อยังไม่มี login

ยังไม่มี Agent Token (รอบทถัดไป) จึงใช้ชั้นป้องกันเท่าที่มี:

- **เปิดพอร์ตก่อนเริ่มรับงาน** (`listenAll`): ถ้าพอร์ต MCP ถูกใช้อยู่ ล้มตั้งแต่ต้นโดยไม่มี REST ที่เริ่มรับคำขอไปแล้ว และตอนปิดใช้ `shutdownAll` ปิดทุก server พร้อมกัน ตัวใดตัวหนึ่งค้างไม่ทำให้อีกตัวไม่ถูกปิด
- **loopback เท่านั้น**: `requireLoopback` ปฏิเสธ `0.0.0.0`, `:8081`, IP จริง และชื่อโดเมน (ไม่ resolve เพราะคำตอบ DNS เปลี่ยนได้) `TestRequireLoopback` 10 กรณี
- **DNS rebinding**: เว็บร้ายทำให้โดเมนของตัวเองชี้ไป 127.0.0.1 แล้วใช้เบราว์เซอร์ของเหยื่ออ่าน server ในเครื่อง SDK ปฏิเสธ `Host` ที่ไม่ใช่ localhost เมื่อคำขอมาทาง loopback (ได้ 403 จริง)
- **cross-site**: `http.CrossOriginProtection` ห่อ handler
- **ขนาด body** ≤ 64 KiB (413), timeout ต่อ tool call 5 วินาที (`tools/list` ไม่มีเพดานนี้), timeout ของ `http.Server` เหมือน REST
- **`ReadOnlyHint` ไม่ใช่สิทธิ์**: เป็นแค่คำใบ้ให้ client; spec เองเตือนว่าอย่าเชื่อ annotation จาก server ที่ไม่น่าไว้ใจ ความปลอดภัยจริงมาจากข้อเท็จจริงว่าโค้ดเรียกแต่เมธอดอ่านของ Service

> `httptest.NewRecorder` ไม่มี "ที่อยู่ฝั่ง server" ที่ SDK ใช้ตัดสิน localhost protection test Host แปลกจึงต้องใช้ `httptest.NewServer` จริง (`postToRealServer`) ตอนแรก test นี้ล้ม เพราะ recorder ผ่านโดยไม่ถูกตรวจ

## 11. ทดสอบ

- **in-memory transport** (`mcp.NewInMemoryTransports`): ต่อ client กับ server ใน process เดียว ไม่ต้องมีพอร์ต
- กรณี: tool มีครบสามตัวและเป็น read-only (ล็อกพื้นผิวทั้งหมดไว้ — เพิ่ม tool ต้องแก้ test โดยรู้ตัว), เดินหน้าด้วย cursor, ตัวกรอง, ไม่รั่ว description, input ผิด 5 แบบ, ชนิดผิดโดน schema (เป็น tool error และไม่ถึงฐานข้อมูล), not found, ข้อผิดพลาดภายใน (ข้อความคงที่ + log), panic ถูกจับ, POST ได้โดยไม่ต้อง `initialize`, GET/DELETE 405, Host แปลก 403, cross-site 403, body เกิน 413

## 12. Common Mistakes

- ลอกตัวอย่าง spec เก่า (มี `initialize`/session) แล้วใช้กับ SDK ใหม่
- ให้ tool เรียก Repository หรือเขียน SQL เอง (ข้ามกฎของ Service)
- คัดลอกกฎ validation มาไว้ใน adapter (แล้วค่อยๆ ไม่ตรงกับ REST)
- คืน `err.Error()` ของ error ภายในให้ model
- bind ที่ `0.0.0.0` เพราะ "ยังไม่มีใครรู้พอร์ต"
- เชื่อ `ReadOnlyHint` แทนการตรวจสิทธิ์
- ส่ง `description` ของสินค้า (ข้อความของผู้ขาย) ให้ model

## 13. ข้อจำกัดที่ยังเหลือ

- ไม่มี login/scope: ใครบนเครื่องนี้ก็เรียกได้ และไม่มี rate limit (ยอมรับบน loopback)
- ไม่ได้ลองกับ MCP Inspector หรือ host จริง จึงไม่รู้ว่า client ตัวไหนรองรับ stateless 2026-07-28 แล้ว
- tool ยังเป็นอ่านอย่างเดียว ยังไม่มี cart (บทถัดไป)
- ชื่อสินค้ายังฝังคำสั่งแฝงได้ (Known Issue เดิม)
- เป็น SDK v1.9.1 (ใหม่กว่า "v1.7+" ในแผน); ติดตั้งแล้ว `go.mod` ของเราไม่ต้องเปลี่ยน go directive แต่เพิ่ม dependency ทางอ้อมหลายตัว (jsonschema-go, golang-jwt, x/oauth2, segmentio/encoding ฯลฯ)
- `openapi.yaml` **ไม่เปลี่ยน**: MCP ไม่ใช่ REST และพฤติกรรมของ REST ไม่เปลี่ยน (cursor แค่ย้ายที่)

## 14. Exercise: tool `list_in_stock_products`

เกณฑ์ผ่าน:

- tool ใหม่รับเฉพาะ `limit` และ `cursor` แล้วคืนเฉพาะสินค้าที่มีสต็อก
- **ห้ามมีกฎธุรกิจใหม่** และห้ามเรียก Service เองซ้ำ
- มี `ReadOnlyHint`; test ล็อกรายการ tool ให้ตรง
- test: หน้าแรก/หน้าถัดไปด้วย cursor, สินค้าสต็อก 0 ไม่โผล่, `limit=101` ได้ข้อความเดียวกับ `search_products`

**เฉลย** (Claude ใส่ตามคำขอผู้เรียน) ใน `api/internal/mcpapi/tools.go`:

```go
func (t *tools) listInStock(ctx context.Context, req *mcp.CallToolRequest, in inStockArgs) (*mcp.CallToolResult, searchOut, error) {
	return t.search(ctx, req, searchArgs{InStockOnly: true, Limit: in.Limit, Cursor: in.Cursor})
}
```

เรียก `t.search` ไม่ใช่ `svc.SearchProducts` โดยตรง: ถ้าซ้ำ การแก้บั๊กใน search ต้องแก้สองที่ test: `TestListInStockProducts`

## 15. Knowledge Check

1. ทำไม MCP adapter ต้องเรียก `catalog.Service` ไม่ใช่ Repository
2. ถ้าตั้ง `Stateless: false` แล้วมี server สองเครื่องหลัง load balancer จะเกิดอะไร
3. `limit=500` ควรเป็น tool error หรือ protocol error แล้ว panic ล่ะ
4. ทำไม `ReadOnlyHint: true` ไม่ใช่การควบคุมสิทธิ์
5. ทำไมต้อง bind ที่ 127.0.0.1 แม้ไม่มีข้อมูลลับ
6. `openapi.yaml` ได้รับผลกระทบไหม
7. ทำไมถึงย้าย cursor ไป `internal/cursor`
8. ทำไมไม่ส่ง `description` ให้ model

### เฉลย

1. กฎ (ความยาว query, ช่วงราคา, ขนาดหน้า) อยู่ใน Service ถ้าข้ามไปเรียก Repository คน/agent จะถูกตัดสินด้วยกฎคนละชุด และต้องแก้หลายที่
2. คำขอที่สองอาจไปถึงเครื่องที่ไม่รู้จัก session id ที่เครื่องแรกออกให้ → error; โหมด stateless ทำให้เครื่องไหนตอบก็ได้
3. `limit=500` = tool error (`isError`) เพราะ model อ่านแล้วแก้เป็นค่าที่ถูกได้ ส่วน panic คือบั๊กของเรา: ต้องไม่รั่วรายละเอียด ตอบข้อความคงที่ และ **ต้องจับเอง** (`recoverTool`) เพราะ SDK ไม่จับ และ handler ไม่ได้รันใต้ `recover` ของ `net/http` ถ้าไม่จับ process ล้มทั้งตัว
4. เป็น hint ที่ client เลือกเชื่อหรือไม่ก็ได้ และ server ไม่ได้บังคับอะไรด้วยมัน สิทธิ์ต้องมาจากการตรวจ token/scope (บทถัดไป) และจากการที่โค้ดเรียกแต่เมธอดอ่าน
5. ไม่มี login ใครที่เข้าถึงพอร์ตได้ก็อ่านได้ และเบราว์เซอร์ของผู้ใช้ถูกหลอกให้ยิงมาที่ localhost ได้ (DNS rebinding) การ bind loopback ตัดเครื่องอื่นออก
6. ไม่ REST ไม่เปลี่ยนพฤติกรรม cursor แค่ย้ายแพ็กเกจ และ MCP ไม่ได้อยู่ใน OpenAPI
7. ทั้งสอง adapter ต้องออก cursor รูปแบบเดียวกัน (opaque) และ MCP import `httpapi` ไม่ได้ (ผิด layer) ก๊อปไปจะ drift
8. เป็นข้อความที่ผู้ขายเขียน ฝังคำสั่งใส่ model ได้ (indirect prompt injection) ชื่อ ราคา สต็อกพอสำหรับค้นและเปรียบเทียบ

## อ่านต่อ

เอกสาร Model Context Protocol (spec 2026-07-28 หัวข้อ Transports และ Tools) และ README ของ `modelcontextprotocol/go-sdk` (ผู้เขียนไม่ได้เปิดหน้าเว็บใน session นี้ ข้อมูลของ SDK มาจากซอร์ส v1.9.1 ที่ดาวน์โหลด)
