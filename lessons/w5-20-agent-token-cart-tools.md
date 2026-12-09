---
id: w5-20-agent-token-cart-tools
phase: mcp
week: 5
title: "Agent Token, Scope และ Cart Tools บน MCP"
tier: must
estimated_hours: 7
prerequisites: [w5-19-mcp-readonly-server, w3-11-session-login, w3-13-cart]
capstone_milestone: M3
outcome: "ออก Agent Token ที่มี scope (เก็บแต่ hash, เห็นครั้งเดียว, ยกเลิกได้ทันที); MCP ต้องมี bearer token ทุก request; ทุก tool ตรวจ scope ในโค้ด; tool ตะกร้าทำงานกับตะกร้าของเจ้าของ token โดยไม่รับ user ID หรือ cart ID จาก model"
tested_with: "Go 1.27.4 (go.mod 1.25.7) · modelcontextprotocol/go-sdk v1.9.1 · PostgreSQL 16 · curl · MCP Inspector และ LLM client จริง: ไม่ได้ทดสอบ"
last_verified: 2026-12-09
---

# บทที่ 20 — Agent Token, Scope และ Cart Tools บน MCP

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| gofmt, `go vet`, golangci-lint v2.15.0 (0 issues), `go test -count=1 ./...` | ✅ |
| `go test -race -count=1 ./...` ใน docker `golang:1.26` พร้อมฐานข้อมูล (migration 0005 ใช้แล้วกับ `marketplace_test`) | ✅ |
| contract suite `authtest` กับ PostgreSQL จริง (6 กรณีใหม่ของ agent token) | ✅ |
| curl กับ server จริง (memory store): ออก token ผ่าน REST, MCP ไม่มี token → 401, token แค่ `cart:read` เรียก `set_cart_quantity` → tool error, token `cart:write` เพิ่มของแล้ว `GET /cart` เห็นรายการเดียวกัน, agent token เรียก `POST /agent-tokens` → 401 | ✅ |
| `govulncheck`, CI บน GitHub Actions | ⏭️ ไม่ได้รัน / ยังไม่ได้ push |
| MCP Inspector และ MCP client จริง | ⏭️ ไม่ได้ทดสอบ (ตามแผนไปบทที่ 21) |
| หน้าเว็บสำหรับออก/ยกเลิก token | ⏭️ ยังไม่มี (ใช้ curl) |

## 1. Learning Objectives

- อธิบายว่าทำไม MCP แบบ stateless ต้องมี "ที่ระบุตัวตน" ในทุก request
- ออก token ที่เก็บแต่ hash, เห็นครั้งเดียว, หมดอายุเอง และยกเลิกได้ทันที
- ออกแบบ scope เป็นชุดปิด และตรวจในโค้ดของทุก tool (fail closed)
- รู้ว่าทำไม tool ตะกร้าไม่รับ `user_id` หรือ `cart_id` (IDOR, confused deputy)
- ป้องกันไม่ให้ agent ออก token เองหรือขยาย scope ของตัวเอง
- จับช่องรั่วใน middleware ของ SDK (ข้อความ error ภายในถูกส่งให้ client)

## 2. ปัญหา

บทที่ 19 เปิดให้ใครบนเครื่องก็เรียกได้ ปลอดภัยเพราะอ่านอย่างเดียว พอมี tool เขียน (ใส่ของในตะกร้า) ต้องตอบสามคำถาม: **ใครเรียก**, **เรียกแทนใคร**, **ทำอะไรได้บ้าง** คำตอบคือ Agent Token หนึ่งอัน: ระบุเจ้าของ (ตะกร้าของใคร) และ scope (ทำอะไรได้)

เส้นความเสี่ยงของระบบเรียงเป็น read → write → money บทนี้ข้ามจาก read ไป write ครั้งแรก

## 3. ตัดสินใจ: ไม่มี `cart_id`

Roadmap เขียนว่า "Explicit Handle (`cart_id`)" แต่ระบบนี้มี **หนึ่งตะกร้าต่อผู้ใช้และไม่มี ID ของตะกร้า** (บทที่ 13) จึงเลือก: **handle คือ bearer token** ที่แนบมากับทุก request

เหตุผล:

1. MCP แบบ stateless ไม่มี session ทุก request ต้องบอกตัวตนเอง token ทำหน้าที่นั้นอยู่แล้ว
2. ถ้า model เขียน `cart_id` เอง มันคือ input ที่ไม่น่าเชื่อถือ ต้องตรวจว่าเป็นของเจ้าของ token ซึ่งก็คือเอา token มาตรวจอยู่ดี `cart_id` เพิ่มได้แต่ช่อง IDOR (เปลี่ยนเลขเพื่อดูตะกร้าคนอื่น)
3. หนึ่งตะกร้าต่อคน `cart_id` ก็คือ `user_id` ซึ่งขัดกฎของโปรเจกต์ว่า "ไม่มี API ไหนรับ user ID"
4. กลับมาคิดใหม่เมื่อผู้ใช้หนึ่งคนมีหลายตะกร้า (เช่น ตะกร้าแยกของ agent ใน W6)

ผลข้างเคียงที่ต้องรู้: agent เขียนลงตะกร้าใบเดียวกับที่คนเห็นบนเว็บ ซึ่งดี เพราะคนตรวจได้ก่อน checkout

## 4. Token และ Scope

| เรื่อง | ค่า | เหตุผล |
|---|---|---|
| รูปแบบ | `mkt_at_` + 256 บิตสุ่ม (base64url) ยาว 50 | prefix ให้ gitleaks/GitHub secret scanning จับได้ และแยกจาก session token |
| เก็บ | SHA-256 เท่านั้น (`agent_tokens.token_hash`) | เหมือน session: ฐานข้อมูลหลุดก็ใช้ token ไม่ได้ hash เร็วพอเพราะเดา 256 บิตไม่ได้ (ต่างจากรหัสผ่าน) |
| ID | `at_` + 128 บิต | ใช้ยกเลิกและเขียนใน log (ไม่ใช่ตัว token) |
| อายุ | 30 วัน ตายตัว | client ไม่เลือกเอง = input น้อยลง และไม่มี token อายุไม่จำกัด |
| Scope | `products:read`, `cart:read`, `cart:write` | ชุดปิดใน `auth.Scope`; ไม่รู้จัก = 422; ซ้ำถูกรวม; เก็บเรียงลำดับ |
| ยกเลิก | `DELETE FROM … WHERE id=$1 AND user_id=$2` | token ทึบ (opaque) ตรวจฐานข้อมูลทุก request จึงมีผลทันที JWT ยกเลิกก่อนหมดอายุไม่ได้ |

ไม่ใส่ `CHECK` ของชื่อ scope ในฐานข้อมูล (มีแค่ `cardinality(scopes) > 0`) เพราะรายชื่อจริงอยู่ใน Go ถ้าก๊อปไปฐานข้อมูลต้องออก migration ทุกครั้งที่เพิ่ม scope

## 5. ใครออก token ได้

`POST /agent-tokens` (body `{name, scopes}`) ใช้ได้เฉพาะ **session cookie** (`RequireUser`) ตอบ 201 พร้อม `Cache-Control: no-store` และตัว token **ครั้งเดียว** `DELETE /agent-tokens/{id}` ตอบ 204 เสมอ (ของคนอื่นหรือไม่มีจริงก็ 204 เพื่อไม่บอกว่ามี token อะไรอยู่)

REST **ไม่รับ bearer token เลย** จึงเกิดสิ่งที่ต้องห้ามไม่ได้: agent ออก token เพิ่มหรือขยาย scope ของตัวเอง (privilege escalation) มี test ยืนยัน (`TestAgentTokenNeedsASession`)

CSRF ใช้ `CrossOriginProtection` ที่มีอยู่ (บทที่ 11)

## 6. ที่อยู่ของโค้ด

| ไฟล์ | หน้าที่ |
|---|---|
| `internal/auth/agent.go` | `AgentToken`, `Scope`, `IssueAgentToken`, `AuthenticateAgent`, `RevokeAgentToken` ไม่รู้จัก MCP หรือ HTTP |
| `internal/auth/repository.go` | เพิ่ม 3 เมธอด (breaking change ของ interface) `authtest` เพิ่ม 6 กรณี ทั้ง memory และ PostgreSQL ต้องผ่าน |
| `migrations/0005_create_agent_tokens.sql` | ตาราง, `ON DELETE CASCADE`, UNIQUE ของ hash |
| `internal/httpapi/accounts/agent_tokens.go` | สองเส้นทางด้านบน |
| `internal/mcpapi/auth.go` | `Authenticator` (interface เล็ก ๆ ที่ `*auth.Service` ทำตาม), verifier, `requireScope` |
| `internal/mcpapi/cart_tools.go` | `view_cart`, `set_cart_quantity` |
| `internal/mcpapi/server.go` | `Deps{Catalog, Cart, Auth}`; ครอบ handler ด้วย bearer middleware |

`cart.Service` ไม่เปลี่ยนเลย: adapter ส่ง user ID ที่ได้จาก token เข้าไป กฎของตะกร้า (1–99, สต็อก, เต็ม 20 รายการ) ยังอยู่ที่เดียว

## 7. Bearer middleware ของ SDK และช่องรั่ว

ต้องใช้ `auth.RequireBearerToken` ของ SDK (import เป็น `mcpauth` เพราะแพ็กเกจเราชื่อ `auth` เหมือนกัน) **ไม่ใช่ middleware ที่เขียนเอง** เพราะ SDK เก็บ `TokenInfo` ไว้ใน context key ของมันเอง และมีเส้นทางนี้เท่านั้นที่ใส่ `req.Extra.TokenInfo` ให้ tool handler

ซอร์ส `auth/auth.go` ของ v1.9.1 มีพฤติกรรมที่ต้องระวัง: ถ้า verifier คืน error ที่ **ไม่ห่อ `ErrInvalidToken`** SDK จะส่ง `err.Error()` ให้ client พร้อม status 500 error ของฐานข้อมูลบอกชื่อตาราง/host ได้ verifier ของเราจึง:

- `auth.ErrUnauthenticated` → `fmt.Errorf("%w", mcpauth.ErrInvalidToken)` (401 `invalid_token`)
- error อื่น → log ของจริง แล้วคืน `errors.New("internal error")`

test: `TestTokenStorageFailureIsFixedTextAndLogged` (repository ที่พังและข้อความมีชื่อตาราง ต้องไม่โผล่ใน body)

ข้อสังเกต: SDK บังคับให้ `Expiration` ไม่เป็นศูนย์ เราตั้งไว้ +1 นาทีเพราะวันหมดอายุจริงตรวจโดย Service กับนาฬิกาของมันเองแล้วใน request เดียวกัน

## 8. ตรวจ scope ในโค้ด

```go
userID, err := requireScope(req, auth.ScopeCartWrite)
```

- อ่านจาก `req.GetExtra().TokenInfo` ถ้าไม่มี (หรือไม่มี user) → **ปฏิเสธ** (fail closed) มี test ที่เรียก tool ผ่าน in-memory pipe ซึ่งไม่มี token เลย
- scope ขาด = **tool error** (`this token does not have the cart:write scope`) ไม่ใช่ HTTP 403 เพราะชื่อ tool รู้ตอน parse body แล้ว middleware ระดับ HTTP ตัดสินไม่ได้ และ model อ่าน tool error ได้
- `tools/list` ยังแสดงทุก tool ให้ทุก token (การกรองตาม scope เป็นงานเสริม)
- ทุก tool ต้องมี scope รวมทั้ง tool ของบทที่ 19 (`products:read`) ไม่มี tool ที่เปิดโดยไม่ตรวจ

`ReadOnlyHint` ยังเป็นแค่ hint test `TestListToolsPinsTheSurface` ล็อกรายการ tool (5 ตัวก่อนทำ Exercise, 6 ตัวหลังทำ) และ annotation: tool ที่เขียนต้องไม่ใช่ read-only และต้อง `IdempotentHint`

## 9. Tool ตะกร้า

| Tool | Scope | Input | หมายเหตุ |
|---|---|---|---|
| `view_cart` | `cart:read` | ไม่มี | ราคาปัจจุบัน ไม่มี description |
| `set_cart_quantity` | `cart:write` | `product_id`, `quantity` (1–99) | **แทนที่** จำนวน ไม่ใช่บวก; ส่งซ้ำได้ ไม่ต้องมี Idempotency-Key |

ทำไมชื่อ `set_cart_quantity` ไม่ใช่ `add_to_cart`: ชื่อต้องพูดความจริง (แทนที่ ไม่ใช่เพิ่ม) แผนเดิมเรียกว่า `add_to_cart` จุดตรวจของ roadmap ("token ไม่มี `cart:write` เรียก `add_to_cart` แล้วถูกปฏิเสธ") ผ่านด้วยชื่อนี้

error: จำนวนนอกช่วง/ไม่พบสินค้า = ข้อความของ Service; `ErrInsufficientStock` และ `ErrCartFull` = ประโยคคงที่ที่ model แก้ตามได้ ที่เหลือ = `internal error: try again later` + log

## 10. ทดสอบ

- `authtest` (ใช้กับ memory และ PostgreSQL): token ไปถึงเจ้าของและ scope, หมดอายุพอดี (`ExpiresAt == now` = หมดแล้ว), เจ้าของไม่มีอยู่, คนอื่นลบไม่ได้ + ลบซ้ำได้, hash ของ session ไม่ใช่ token และกลับกัน, ctx ที่ยกเลิก
- `auth` Service: prefix, เก็บแต่ hash, validation ทุกข้อ, ขอบวันหมดอายุด้วยนาฬิกาปลอม, ยกเลิกแล้ว authenticate ไม่ผ่าน, token ยาวเกินไม่ถึง repository
- `httpapi`: contract test ครบทุก status ใหม่ใน `openapi.yaml`, ไม่มี cookie = 401, bearer อย่างเดียว = 401, body ที่อ้าง `user_id` = 400
- `mcpapi`: ไม่มี/ผิด token = 401 + `invalid_token`, scope ของทุก tool (ตารางละหนึ่งแถว) พร้อมตรวจว่าตะกร้าไม่เปลี่ยน, ตะกร้าของใครของมัน (สองผู้ใช้), จำนวน 0/100/เกินสต็อก/ตะกร้าเต็ม, ยกเลิกแล้ว request ถัดไป 401
- test ของบทที่ 19 เปลี่ยนจาก in-memory pipe เป็น `httptest.NewServer` + `StreamableClientTransport` ที่แนบ `Authorization` (pipe ไม่มี token) **ยืนยันแล้วว่า client ของ SDK คุยกับ server แบบ stateless ได้**

## 11. Common Mistakes

- ให้ tool รับ `user_id` หรือ `cart_id` จาก model
- เชื่อ `ReadOnlyHint` แทนการตรวจ scope
- เขียน bearer middleware เองแทนของ SDK (แล้ว tool อ่าน token ไม่ได้)
- ปล่อย error ภายในไปถึง verifier ของ SDK (รั่วเป็น body 500)
- เก็บ token ตัวจริงหรือ log มัน
- ให้ REST รับ agent token (agent ออก token เองได้)
- ใช้ JWT แล้วยกเลิกไม่ได้
- ตั้งชื่อ tool ว่า "add" ทั้งที่แทนที่

## 12. ข้อจำกัดที่ยังเหลือ

- ไม่มีหน้าเว็บและไม่มี `GET /agent-tokens` (ดูรายการ token ไม่ได้ ต้องจำ `id` ที่ได้ตอนออก); ไม่จำกัดจำนวน token ต่อผู้ใช้
- token หมดอายุไม่ถูกลบ
- ไม่มี rate limit และ audit log (W6)
- 401 ที่ไม่มี token ไม่มี header `WWW-Authenticate` (ตั้ง `ResourceMetadataURL` ภายหลัง)
- ทุก request ของ MCP ค้นฐานข้อมูลหนึ่งครั้ง
- ยังฟังเฉพาะ loopback เพราะ token วิ่งโดยไม่มี TLS
- `tools/list` โชว์ tool ที่ token ใช้ไม่ได้
- ไม่ได้ลองกับ MCP Inspector หรือ client จริง (บทที่ 21)

## 13. Exercise: tool `remove_from_cart`

เกณฑ์ผ่าน:

- tool ใหม่ต้องมี `cart:write` รับเฉพาะ `product_id` และคืนตะกร้าทั้งใบ
- ลบสินค้าที่ไม่ได้อยู่ในตะกร้า **ไม่ใช่ error** (กฎอยู่ใน `cart.Service.Remove` อยู่แล้ว)
- **ห้ามมีกฎธุรกิจใหม่** และไม่เรียก Repository
- token ที่มีแค่ `cart:read` ถูกปฏิเสธ และตะกร้าไม่เปลี่ยน
- แก้ test ที่ล็อกรายการ tool (`TestListToolsPinsTheSurface`, `writeTools`) ให้ตรงกับของใหม่

**เฉลย** (Claude ใส่ตามคำขอผู้เรียน) ใน `api/internal/mcpapi/cart_tools.go`:

```go
c, err := t.cart.Remove(ctx, userID, in.ProductID)
if err != nil {
	return nil, cartOut{}, toolError(t.logger, "remove_from_cart", err)
}
return nil, toCartOut(c), nil
```

ก่อนบรรทัดนี้มี `requireScope(req, auth.ScopeCartWrite)` เหมือน `set_cart_quantity` เรียก `Service.Remove` ซึ่งตัดสินเรื่อง "ไม่มีในตะกร้า = ไม่ใช่ error" อยู่แล้ว โค้ดของ tool จึงไม่มีกฎเพิ่ม annotation เป็น `IdempotentHint` (ลบซ้ำผลเท่าเดิม) test: `TestRemoveFromCart`, แถวใหม่ใน `TestScopeIsCheckedForEveryTool`, และรายการใน `TestListToolsPinsTheSurface` (6 tool, `writeTools` มี 2 ตัว)

## 14. Knowledge Check

1. ทำไม token นี้ใช้ SHA-256 ไม่ใช่ argon2
2. ทำไมแสดง token ครั้งเดียว
3. ทำไม bearer token เรียก `POST /agent-tokens` ไม่ได้
4. ทำไมไม่มีพารามิเตอร์ `cart_id` หรือ `user_id` (IDOR, confused deputy)
5. ทำไมตรวจ scope ในโค้ด ไม่ใช้ `ReadOnlyHint`
6. token ทึบกับ JWT ต่างกันอย่างไรเรื่องการยกเลิก
7. ทำไมยังฟังเฉพาะ loopback
8. scope ขาดควรเป็น tool error หรือ HTTP 403
9. ทำไม `set_cart_quantity` ไม่ต้องมี Idempotency-Key
10. ทำไม verifier ต้องซ่อน error ของฐานข้อมูล
11. ลบผู้ใช้แล้ว token ของเขาเป็นอย่างไร

### เฉลย

1. Token มี 256 บิตสุ่ม เดาไม่ได้แม้ hash เร็ว argon2 ช้าโดยตั้งใจเพื่อรหัสผ่านที่คนตั้งเอง (entropy ต่ำ) ถ้าใช้กับ token จะทำให้ทุก request ของ agent ช้าและกินหน่วยความจำ 19 MiB โดยไม่ได้ความปลอดภัยเพิ่ม
2. เซิร์ฟเวอร์เก็บแต่ hash จึงแสดงซ้ำไม่ได้ และการไม่เก็บตัวจริงคือประโยชน์ (ฐานข้อมูลหลุดก็ใช้ไม่ได้) ทางเดียวที่ทำพลาดคือผู้ใช้ทำหาย ให้ออกใหม่
3. ถ้า agent ออก token ได้ ก็ขยาย scope ตัวเองได้ (เช่นขอ `cart:write` เพิ่มเอง) การออก token เป็นการตัดสินใจของคน ซึ่งพิสูจน์ด้วย session cookie
4. ค่าจาก model คือ input ที่ไม่น่าเชื่อถือ ถ้าเลือกตะกร้าได้ ก็อ่าน/เขียนตะกร้าคนอื่นได้ (IDOR) หรือหลอก agent ให้ทำแทนคนอื่น (confused deputy) ให้ token เป็นตัวบอกเจ้าของ ไม่มีอะไรให้เดา
5. `ReadOnlyHint` ไม่ได้บังคับอะไรและ client เลือกเชื่อหรือไม่ก็ได้ สิทธิ์ต้องมาจากโค้ดฝั่ง server ที่ตรวจ token และ fail closed เมื่อข้อมูลหาย
6. token ทึบ: ค้นฐานข้อมูลทุกครั้ง ลบแถวแล้วหยุดทันที JWT: ตรวจลายเซ็นโดยไม่แตะฐานข้อมูล ยกเลิกก่อนหมดอายุไม่ได้ถ้าไม่มี blocklist ซึ่งก็คือการค้นฐานข้อมูลอยู่ดี
7. token วิ่งบน HTTP ธรรมดา ใครอยู่บนเส้นทางก็คัดลอกได้ และเบราว์เซอร์ถูกหลอกให้ยิง localhost ได้ (DNS rebinding) loopback ตัดทั้งสอง จนกว่าจะมี TLS
8. tool error: ชื่อ tool รู้หลัง parse body ซึ่ง middleware HTTP ทำไม่ได้ และ model อ่าน tool error แล้วแก้ได้ (ขอ scope เพิ่มจากคน) protocol error ที่ model มองไม่เห็นไม่มีประโยชน์
9. มัน **แทนที่** จำนวน ส่งซ้ำกี่ครั้งผลก็เท่าเดิม (idempotent โดยธรรมชาติ) Idempotency-Key จำเป็นกับการกระทำที่เกิดผลซ้ำสะสม เช่นสร้างสินค้า หรือในอนาคต ชำระเงิน
10. SDK ส่ง `err.Error()` ของ error ที่ไม่ใช่ `ErrInvalidToken` ให้ client พร้อม 500 error จากฐานข้อมูลบอกชื่อตารางและ path ได้ จึงต้อง log เองแล้วคืนข้อความคงที่ (เหมือนกฎ "ห้ามส่ง error ภายในให้ client")
11. ถูกลบตามด้วย `ON DELETE CASCADE` (`agent_tokens.user_id` อ้าง `users`) ไม่มี token กำพร้า

## อ่านต่อ

เอกสาร Model Context Protocol (spec 2026-07-28 หัวข้อ Authorization) และ RFC 6750 (Bearer Token), RFC 9728 (Protected Resource Metadata) ผู้เขียนไม่ได้เปิดหน้าเว็บใน session นี้ ข้อมูลของ SDK มาจากซอร์ส v1.9.1 ที่ดาวน์โหลดแล้ว
