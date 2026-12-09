# PROJECT_STATE

> อัปเดตล่าสุด: 9 ธ.ค. 2026 · โดย: บทที่ 20 Agent Token, Scope และ Cart Tools

## Current
- Week: 5
- Phase: MCP
- Milestone: M1 (เริ่มแล้ว)
- สถานะ: บทที่ 1–7 และ Exercise ทั้งหมดเสร็จ (Claude ทำตามคำขอผู้เรียน 8 ธ.ค. 2026); บทที่ 8 เสร็จ; บทที่ 9 เสร็จ; บทที่ 10 เสร็จ; บทที่ 11 เสร็จ; บทที่ 12 เสร็จ; บทที่ 13 เสร็จ; บทที่ 14 เสร็จ; บทที่ 15 เสร็จ; บทที่ 16 เสร็จ; บทที่ 17 เสร็จ; บทที่ 18 เสร็จ (merge แล้วใน PR #29); บทที่ 19 เสร็จ (PR #31); บทที่ 20 พร้อมเรียน (ยังไม่ push)
- หมายเหตุ: ข้าม Prompt 02 (Platform) และ 03 (curriculum.json) ตามคำขอให้เริ่มบทแรกเลย บทเรียนมี frontmatter พร้อมใช้กับ Platform ภายหลัง

## Decisions Log
| วันที่ | การตัดสินใจ | เหตุผล | สถานะ |
|---|---|---|---|
| 2026-12-01 | Portfolio หลัก = Capstone; Learning Platform จำกัด 6 ชม. | เวลา 168 ชม. ไม่พอทำทั้งสองอย่างเต็มรูปแบบ | อนุมัติ (v2 prompts) |
| 2026-12-01 | Go เป็นเจ้าของ Business Logic และ DB | Human/Agent ใช้ Logic ชุดเดียว | อนุมัติ (v2 prompts) |
| 2026-12-01 | MCP Server เขียนด้วย Go (go-sdk v1.7+) | เรียก Service Layer ตรง; SDK รองรับ Spec 2026-07-28 | อนุมัติ 2026-12-09 (ผู้เรียนเลือกในบทที่ 19) |
| 2026-12-09 | MCP รันด้วย flag `-mcp-addr` ใน `cmd/api` (ไม่แยก `cmd/mcp`); `internal/mcpapi` เรียก `*catalog.Service` ตัวเดียวกับ REST; ปัก SDK v1.9.1 (go directive 1.25.0 ไม่ต้องแก้ go.mod ของเรา) | ใช้ข้อมูลและกฎชุดเดียวกัน (รวม memory store); SDK ล่าสุดที่ตรวจจากซอร์สจริง | อนุมัติ 2026-12-09 (flag); ปักเวอร์ชัน รออนุมัติ |
| 2026-12-09 | MCP: `Stateless: true`, `JSONResponse: true`, ฟังเฉพาะ loopback (ปฏิเสธ `0.0.0.0` และชื่อโดเมนที่ไม่ใช่ localhost), `CrossOriginProtection`, body ≤ 64 KiB, timeout 5 วินาทีต่อ call, tool ทั้งหมด `ReadOnlyHint`; error ผิดกฎ = tool error, error ภายใน = ข้อความคงที่ + log; ไม่ส่ง `description` ของสินค้า; ราคาเป็นสตางค์เท่านั้น | ยังไม่มี login ของ agent; กัน DNS rebinding/CSRF; กัน prompt injection ผ่านข้อความผู้ขาย | รออนุมัติ |
| 2026-12-09 | ย้าย cursor ไป `internal/cursor` (`Encode`/`Decode`/`ErrBad`) ใช้ร่วม REST และ MCP | MCP import `httpapi` ไม่ได้ และไม่ควรมี cursor สองแบบ | ทำแล้ว (test เดิมย้ายไปด้วย) |
| 2026-12-01 | sqlc + pgx | Type-safe, SQL โปร่งใส | **แก้แล้ว 2026-12-05: ใช้ pgx ตรง ๆ ในบทที่ 3** (sqlc รันใน sandbox ไม่ได้) sqlc เป็น refactor ทางเลือกภายหลัง |
| 2026-12-05 | POST /products: เซิร์ฟเวอร์ออก ID (`p_`+crypto/rand 128 บิต), body ≤ 64 KiB, DisallowUnknownFields, 400/413/415/422 | กัน upsert เขียนทับ, กัน body ใหญ่/typo | รออนุมัติ |
| 2026-12-05 | เลื่อน pagination จากบทที่ 4 ไปบทที่ 5 | ต้องแก้ Repository interface + โค้ด pgx ที่ยังคอมไพล์จริงไม่ได้ | ทำแล้ว (บทที่ 5) |
| 2026-12-08 | Pagination แบบ keyset (id > after) + cursor opaque (base64url ของ id) + `next_cursor` null ที่หน้าสุดท้าย; default 20 / max 100; ย้าย in_stock ลง Repository; Limit<1 = error | OFFSET ช้าลงตามความลึกและซ้ำแถวเมื่อมีการแทรก; กรองหลัง LIMIT ให้หน้าผิด | รออนุมัติ |
| 2026-12-08 | Repository.Search รับ `SearchParams` (breaking change ของ interface) | ต้องส่ง limit/after/in_stock ลงฐานข้อมูล | ทำแล้ว |
| 2026-12-05 | เลือก store ด้วย flag `-store memory\|postgres` ไม่ fallback เงียบ | กันข้อมูลหายใน production เมื่อลืมตั้ง DATABASE_URL | รออนุมัติ |
| 2026-12-05 | PostgreSQL 16 สำหรับ dev; migration เป็น SQL + `scripts/migrate.sh` (forward-only) | ซัพพอร์ตถึง 2028-11; ก่อน W8 พิจารณา golang-migrate/goose | รออนุมัติ |
| 2026-12-05 | integration test ใช้ DB ชื่อลงท้าย `_test` เท่านั้น (TRUNCATE) | กันลบข้อมูลพัฒนา | อนุมัติ (ในโค้ด) |
| 2026-12-01 | Human: Session Cookie | เร็วและปลอดภัยพอสำหรับ MVP | อนุมัติ 2026-12-08 (ผู้เรียนเลือกเป็นหัวข้อบทที่ 11) |
| 2026-12-01 | Agent: Scoped Token | เร็วและปลอดภัยพอสำหรับ MVP | รออนุมัติ (สร้างแล้วในบทที่ 20 ตามแถวด้านล่าง) |
| 2026-12-09 | Agent token: `mkt_at_`+256 บิต, เก็บ SHA-256 อย่างเดียว, ID `at_`+128 บิต, อายุ 30 วันตายตัว, scope ชุดปิด `products:read`/`cart:read`/`cart:write` (ต้องมีอย่างน้อยหนึ่ง); ยกเลิกด้วยการลบแถว (`WHERE id AND user_id`); migration 0005 `agent_tokens` | token ทึบยกเลิกได้ทันที; ฐานข้อมูลหลุดก็ใช้ไม่ได้; ไม่มี CHECK ของชื่อ scope ในฐานข้อมูล | รออนุมัติ |
| 2026-12-09 | `POST /agent-tokens` / `DELETE /agent-tokens/{id}` ใช้ session cookie เท่านั้น; REST ไม่รับ bearer; แสดง token ครั้งเดียว + `no-store`; DELETE ตอบ 204 เสมอ | agent ออก token เองหรือขยาย scope ไม่ได้; ไม่บอกว่า token ของคนอื่นมีอยู่ | รออนุมัติ |
| 2026-12-09 | MCP ต้องมี bearer ทุก request ผ่าน `RequireBearerToken` ของ SDK (ไม่เขียนเอง); verifier ซ่อน error ภายใน (SDK จะส่ง `err.Error()` พร้อม 500 ถ้าไม่ห่อ `ErrInvalidToken`); ยังฟังเฉพาะ loopback (เหตุผลใหม่: ไม่มี TLS) | เฉพาะ middleware ของ SDK ที่ใส่ TokenInfo ให้ tool; กันรั่วชื่อตาราง | รออนุมัติ |
| 2026-12-09 | ทุก tool ตรวจ scope ในโค้ด (`requireScope`, fail closed); scope ขาด = tool error ไม่ใช่ 403; tool ของบทที่ 19 ต้องมี `products:read` (breaking สำหรับผู้เรียก loopback เดิม); `tools/list` โชว์ทุก tool | model อ่าน tool error ได้; ไม่มี tool ที่เปิดโดยไม่ตรวจ | รออนุมัติ |
| 2026-12-09 | ไม่มี `cart_id`: handle ของ MCP แบบ stateless = bearer token, tool ตะกร้าไม่รับ user ID/cart ID; ชื่อ tool `set_cart_quantity` (แทนที่จำนวน) แทน `add_to_cart` ของ roadmap; agent เขียนลงตะกร้าใบเดียวกับที่คนเห็นบนเว็บ | หนึ่งตะกร้าต่อผู้ใช้ จึง `cart_id` = `user_id`; ลดช่อง IDOR; ชื่อต้องตรงพฤติกรรม | รออนุมัติ |
| 2026-12-09 | `auth.Repository` เพิ่ม `CreateAgentToken`/`AgentByTokenHash`/`DeleteAgentToken` (breaking change); `mcpapi.NewHandler`/`NewServer` รับ `Deps{Catalog, Cart, Auth}`; test ของ MCP ใช้ HTTP จริง + `StreamableClientTransport` | หนึ่ง store ต่อ domain; in-memory pipe ไม่มี token | ทำแล้ว (รออนุมัติการออกแบบ) |
| 2026-12-09 | เลื่อน MCP Inspector และ client จริงไปบทที่ 21 | ยังไม่รู้ว่า client ตัวไหนรองรับ spec 2026-07-28 แบบ stateless ต้องมีบันทึกทดสอบของมันเอง | รออนุมัติ |
| 2026-12-08 | argon2id (m=19 MiB, t=2, p=1, รูปแบบ PHC); รหัส 15–128 ตัวอักษร | ค่าขั้นต่ำของ OWASP/NIST (ไม่ได้เปิดเอกสารตรวจใน session) | รออนุมัติ |
| 2026-12-08 | token สุ่ม 32 ไบต์ เก็บเฉพาะ SHA-256; cookie `__Host-session` HttpOnly/Secure/SameSite=Lax; อายุ 7 วันไม่ต่ออายุ | ฐานข้อมูลหลุดก็ใช้ login ไม่ได้ | รออนุมัติ |
| 2026-12-08 | กัน CSRF ด้วย `http.CrossOriginProtection` ตอบ 403 Problem; สมัครแล้วไม่ login อัตโนมัติ | ไม่ต้องมี CSRF token | รออนุมัติ |
| 2026-12-08 | ปัก golang.org/x/crypto v0.55.0 | บทนี้ไม่เปลี่ยน go directive (ใหม่กว่านี้ต้อง 1.26); GO-2026-6354/6355 อยู่ใน x/crypto/ssh ซึ่งไม่ได้ใช้ | ทำแล้ว |
| 2026-12-08 | เว็บเก็บสถานะ login ใน React Context จาก GET /me; ไม่เขียน Web Storage; หลัง login เรียก /me ยืนยันว่า cookie ถูกเก็บ | token อยู่ใน cookie HttpOnly ที่เดียว | รออนุมัติ |
| 2026-12-08 | Vite proxy ไม่ตั้ง `changeOrigin` | ให้ `Host` ตรงกับ `Origin` สำหรับเบราว์เซอร์ที่ไม่ส่ง `Sec-Fetch-Site` | ทำแล้ว |
| 2026-12-08 | บทที่ 13 ทำ API และ web ในบทเดียว | ผู้เรียนเลือก | อนุมัติ 2026-12-08 |
| 2026-12-08 | Cart: หนึ่งตะกร้าต่อผู้ใช้ (ไม่มี cart_id); `PUT` ตั้งจำนวน 1–99; `PUT`/`DELETE` ตอบ 200 พร้อมตะกร้าทั้งใบ | ส่งซ้ำได้โดยไม่ต้องมี Idempotency-Key | รออนุมัติ |
| 2026-12-08 | Cart ไม่จองสต็อกและไม่เก็บราคา; FK เป็น ON DELETE CASCADE | ตัดสต็อกจริงตอน checkout | รออนุมัติ |
| 2026-12-08 | `internal/cart` ใช้ error ของ `catalog`; อ่านสินค้าทีละรายการ (N+1) | ไม่ต้องเปลี่ยน interface ของ catalog | รออนุมัติ |
| 2026-12-09 | Idempotency-Key กับ POST /products: ไม่บังคับ; 1–255 ASCII ที่มองเห็น (ผิด = 400); ขอบเขตผู้ใช้ + key; อายุ 24 ชม. | client เดิมไม่พัง; ผู้ใช้ไม่เห็นผลของกัน | รออนุมัติ |
| 2026-12-09 | key เดิมค่าเดิม = 201 สินค้าตอนสร้าง; ค่าต่าง = 422 (เทียบ SHA-256 หลัง trim); คำขอซ้อนกันรอแล้วได้ผลเดิม ไม่ตอบ 409 | ไม่ต้องเก็บสถานะ "กำลังทำ" | รออนุมัติ |
| 2026-12-09 | เก็บเฉพาะความสำเร็จ; สินค้าและ key อยู่ใน transaction เดียว (`Repository.CreateOnce`, breaking change); เก็บสำเนาสินค้าในตาราง key | 4xx/5xx/timeout ส่งซ้ำได้; คำตอบซ้ำไม่เปลี่ยนตาม stock | รออนุมัติ |
| 2026-12-01 | Payment = Sandbox ของ Provider จริง | ห้ามเงินจริง | อนุมัติ (v2 prompts) |
| 2026-12-01 | Vue ใช้เปรียบเทียบเท่านั้น | ผู้เรียนรู้ Vue แล้ว | รออนุมัติ |
| 2026-12-09 | LLM Provider = Anthropic | ผู้เรียนเลือก | อนุมัติ 2026-12-09 |
| 2026-12-09 | agent/ ใช้ Python 3.12 + uv (3.10 ใน PATH หมดอายุแล้ว) | — | รออนุมัติ |
| 2026-12-09 | default `claude-opus-5-5`, เปลี่ยนด้วย `AGENT_MODEL`; effort `medium`; `fallbacks="default"` | ค่าเริ่มต้นของ SDK docs; haiku ถูกกว่าสำหรับพัฒนา | รออนุมัติ |
| 2026-12-09 | JSON Schema เขียนมือ + Pydantic ตรวจซ้ำ; model คืนบาทเป็น string โค้ดแปลงเป็นสตางค์; คำค้นสูงสุด 3 คำ (ไทย/อังกฤษ) | model output ไม่น่าเชื่อถือ; ชื่อสินค้าเป็นอังกฤษ | รออนุมัติ |
| 2026-12-09 | ตัวกรองราคาใน API: `min_price_satang`/`max_price_satang` รวมขอบ, กรองก่อน limit; ไม่ใช่เลข = 400, นอกช่วงหรือ min > max = 422 | กรองหลัง LIMIT ให้หน้าขาด | รออนุมัติ |
| 2026-12-09 | เขียน tool loop เอง ไม่ใช้ `tool_runner`; สูงสุด 4 รอบ, 3 call ต่อรอบ, รอบสุดท้าย `tool_choice: none`; timeout 5 วินาที | ให้เห็นขั้นตรวจและจำกัดค่าใช้จ่าย | รออนุมัติ |
| 2026-12-09 | tool เป็น GET อย่างเดียว (`search_products`, `get_product`); ไม่ส่ง description ให้ model | ลดช่องทาง prompt injection | รออนุมัติ |
| 2026-12-09 | agent เปิด HTTP server ด้วย stdlib `ThreadingHTTPServer` (sync, ไม่เพิ่ม dependency); ทางเลื่อนระดับ = Starlette + uvicorn | SDK, httpx2 และ tool loop เป็น sync; เห็นทุก header; ไม่มี package ใหม่ให้ตรวจ | รออนุมัติ |
| 2026-12-09 | ส่งคำตอบเป็น SSE ผ่าน `POST /chat` อ่านด้วย `fetch` + `ReadableStream`; event `text`/`reset`/`tool`/`done`/`error` (รหัส error คงที่ ไม่ส่งข้อความ exception); จบด้วย done หรือ error อย่างเดียว | `EventSource` ส่ง POST ไม่ได้; WebSocket เกินจำเป็น | รออนุมัติ |
| 2026-12-09 | server ฟังเฉพาะ loopback `127.0.0.1:8090` (`AGENT_ADDR` อื่นถูกปฏิเสธ); ตรวจ `Host` allow-list, `Sec-Fetch-Site`/`Origin`, `application/json`; Vite proxy `/agent` ไม่ตั้ง `changeOrigin` | endpoint เสียเงินและไม่มี TLS; กัน CSRF และ DNS rebinding | รออนุมัติ |
| 2026-12-09 | ต้อง login: ส่งเฉพาะ cookie `__Host-session` ที่ผ่าน allow-list ไป `GET /me` ของ Go ด้วย `httpx2.Client` แยกจากของ tools; 401 ไม่ login, 503 ตรวจไม่ได้; ไม่เปลี่ยน Go API และ openapi.yaml | cookie jar ของ client ร่วมอาจรั่วข้ามผู้ใช้ | รออนุมัติ |
| 2026-12-09 | ขีดจำกัดของ chat: body ≤ 4096 ไบต์, ข้อความ 1–500 ตัวอักษร, ตอบพร้อมกัน 2 คำถาม (เกิน = 503), socket timeout 15 วินาที, model timeout 60 วินาที (connect 5), SDK `max_retries=2` | คุมค่าใช้จ่ายและ thread | รออนุมัติ |
| 2026-12-09 | Retry: SDK retry ก่อน stream เริ่มเท่านั้น; ไม่ retry กลาง stream; ปุ่มลองใหม่ในหน้าส่งคำถามเดิมเป็น request ใหม่; backoff เอง, rate limit ต่อผู้ใช้, provider adapter เลื่อนไปบทที่ 18 | ข้อความจะซ้ำและจ่ายสองรอบ | รออนุมัติ |
| 2026-12-09 | ยกเลิก: เขียน socket ล้ม → `ClientGone` → `with messages.stream` ปิด connection; ไม่ตรวจตอน model คิดเงียบ ๆ | ไม่มี async | รออนุมัติ |
| 2026-12-09 | `final_text` ใช้เฉพาะ block หลัง `fallback` สุดท้าย และหน้าเว็บล้างคำตอบเมื่อได้ `reset` หรือ `refused`; แสดงคำตอบเป็น plain text | text ของ model ที่ถอยไม่ใช่คำตอบ; คำตอบเป็น input ที่ไม่น่าเชื่อถือ | รออนุมัติ |
| 2026-12-09 | หนึ่ง request = หนึ่งคำถาม ไม่มีความจำ; `agent/tests/manual_fake_server.py` เป็น server ปลอมสำหรับดูหน้าเว็บโดยไม่มี key; `scripts/dev.sh` ยังไม่เปิด agent | ขอบเขตบทเรียน | รออนุมัติ |
| 2026-12-09 | retry เขียนเอง (`retry.py`) ใช้กับทุก provider; ปิด `max_retries` ของ SDK; retry เฉพาะ 408/409/429/5xx และ network error, เฉพาะตอน `stream().__enter__` (ก่อน byte แรก); backoff แบบ full jitter (base 1, cap 8), 3 ครั้ง, deadline 20 วินาที; `Retry-After` รับเฉพาะเลขวินาที เกิน 20 = เลิก | นโยบายเดียวทุก provider; กันเรียกซ้อน 3×3; ไม่ส่งข้อความซ้ำกลาง stream | รออนุมัติ |
| 2026-12-09 | rate limit ต่อผู้ใช้แบบ token bucket (burst 5, เติม 1 ต่อนาที, จำ 10,000 คนแบบ LRU) ใน memory; 429 + `Retry-After`; ใช้โทเคนท้ายสุดหลังผ่านตรวจ slot; ตรวจใต้ lock เดียว | O(1) ต่อผู้ใช้; 503 ไม่เสียโทเคน; restart แล้วรีเซ็ต (ยอมรับบน loopback) | รออนุมัติ |
| 2026-12-09 | `LLMError` เก็บ `status` และ `retry_after`; `error_code` ให้ `LLMError` เป็น `model_error` (เดิมเป็น `bad_answer` เพราะสืบทอด `ExtractionError`) | แก้บั๊กข้อความผิดตอน Gemini 429/503 | ทำแล้ว |

## Verified Versions
| รายการ | เวอร์ชัน | ตรวจเมื่อ | แหล่ง |
|---|---|---|---|
| MCP Spec | 2026-07-28 | 2026-12-01 | https://blog.modelcontextprotocol.io/posts/2026-07-28/ |
| MCP Go SDK | v1.7.0+ | 2026-12-01 | https://github.com/modelcontextprotocol/go-sdk |
| OAuth 2.1 | draft-ietf-oauth-v2-1-17 (Draft) | 2026-12-01 | https://datatracker.ietf.org/doc/html/draft-ietf-oauth-v2-1 |
| ACP | 2026-04-17 | 2026-12-01 | https://docs.stripe.com/agentic-commerce/acp |
| UCP | 2026-01-11 | 2026-12-01 | https://developers.googleblog.com/en/under-the-hood-universal-commerce-protocol-ucp/ |
| AP2 | v0.2 | 2026-12-01 | https://ap2-protocol.org/ap2/specification/ |
| PostgreSQL | 19.0 GA (2026-11-19); 18.7; 16.x (ทดสอบ 16.15, ซัพพอร์ตถึง 2028-11-09) | 2026-12-04 | https://www.postgresql.org/support/versioning |
| pgx v5 | v5.13.0 (ใน go.mod); go directive = 1.25.7; toolchain = go1.26.11 | 2026-12-08 | api/go.mod |
| Go (ที่ใช้ทดสอบ) | go1.27.4 windows/amd64; `-race` รันใน image golang:1.26 (ก่อนหน้านี้ใช้ 1.25); go.mod = 1.25.7, toolchain go1.26.11 (CI ใช้ตัวนี้) | 2026-12-08 | เครื่องผู้เรียน |
| MCP Go SDK (ที่ใช้จริง) | v1.9.1 (go directive 1.25.0; จาก `go list -m -versions` 2026-12-09, ซอร์ส `streamable.go` อ่านแล้ว) | 2026-12-09 | proxy.golang.org / api/go.mod |
| anthropic (Python SDK) | 1.17.0; pydantic 2.14.4; pytest 9.2.0; ruff 0.17.6; Python 3.12.1; uv 0.7.14 | 2026-12-09 | agent/uv.lock |

## Done
- [x] รีวิวและปรับชุด Prompt เป็น v2
- [x] ร่าง Roadmap 8 สัปดาห์ + Cut List (ROADMAP.md)
- [x] บทที่ 1 Go Fundamentals (lessons/w1-01-go-fundamentals.md)
- [x] โค้ด api/internal/catalog: Product, Repository, MemoryRepository, Service + tests (go vet, go test -race ผ่าน)
- [x] ทดสอบเฉลย Exercise ReserveStock แล้ว (ไม่ได้ใส่ใน api/ เพื่อให้ผู้เรียนทำเอง)
- [x] บทที่ 2 context + net/http (lessons/w1-02-context-and-http.md)
- [x] api/internal/httpapi (handler, Problem Details, middleware 4 ตัว) + cmd/api (timeouts, graceful shutdown) — go vet, go test -race ผ่าน; test ที่พึ่งเวลารัน -count=30 ผ่าน; รัน server จริงด้วย curl และ SIGINT แล้ว
- [x] ลบ cmd/demo (แทนที่ด้วย cmd/api); MemoryRepository เช็ค ctx.Err()

- [x] บทที่ 3 PostgreSQL + pgx (lessons/w1-03-postgresql-pgx.md)
- [x] migrations/0001, scripts (migrate.sh, seed.sql, init-test-db.sql), docker-compose.yml — SQL/สคริปต์รันจริงบน PostgreSQL 16.15
- [x] internal/catalog/repotest (contract suite) — MemoryRepository ผ่านจริง (-race)
- [x] internal/postgres — คอมไพล์กับ pgx v5.13.0 จริง; integration test บน PostgreSQL 16 ผ่าน (`-race -count=3`, ไม่มี SKIP)

- [x] บทที่ 4 POST /products + OpenAPI (lessons/w1-04-post-products-validation-openapi.md)
- [x] httpapi/decode.go, create_test.go; catalog: AddProduct, id.go, ขีดจำกัดความยาว — go vet, gofmt, go test -race -count=3 ผ่าน; curl 201/422/400/415/413 รันจริง
- [x] api/openapi.yaml — YAML อ่านได้, $ref ครบ, method+path ตรงกับโค้ด (ยังไม่ผ่านตัวตรวจ OpenAPI จริง)

- [x] บทที่ 5 Pagination (lessons/w1-05-pagination.md)
- [x] catalog: SearchParams/SearchInput/Page; httpapi: limit+cursor (cursor.go, paging_test.go); repotest: 10 กรณี paging — go vet, gofmt, go test -race -count=3 ผ่าน; curl เดินครบ 3 หน้า
- [x] SQL ใหม่ของ postgres: ตรวจ 24 กรณีบน PostgreSQL 16.15 จริง + EXPLAIN keyset vs OFFSET (200,000 แถว)
- [x] postgres/repository.go (Search ใหม่): ผ่าน contract suite กับฐานข้อมูลจริง
- [x] openapi.yaml: เพิ่ม limit, cursor, next_cursor (ยังไม่ผ่านตัวตรวจ OpenAPI จริง)

- [x] บทที่ 6 ปิด W1 (lessons/w1-06-week1-wrapup.md): ตรวจโค้ดตัวเอง พบบั๊ก SearchProducts นับ query เป็นไบต์ (ไทยถูกปฏิเสธผิด) → แก้ด้วย RuneCountInString + test (ล้มก่อน/ผ่านหลัง); เพิ่ม scripts/verify.sh (PASS/FAIL/SKIP แยกกัน; ทดสอบกิ่งไม่มี pgx แล้ว)
- [x] Checkpoint W1: `go test -race ./...` ผ่านทุกแพ็กเกจ; checklist 5.7 ผ่าน (ขั้น 12 ปิด process ด้วย kill ไม่ใช่ Ctrl+C); Platform ข้าม
- [x] บทที่ 7 React เทียบ Vue (lessons/w2-07-react-product-list.md) + web/: ค้นหา, in_stock, โหลดเพิ่ม — test 3 กรณีและ build ผ่าน; ดูหน้าจริงกับ Go API ใน Edge headless (ปุ่มโหลดเพิ่มยังไม่ได้ลองกับ API จริง)

- [x] บทที่ 8 contract test (lessons/w2-08-openapi-contract-test.md): httpapi/contract_test.go; openapi.yaml เพิ่ม 500/503; เอกสารผ่านตัวตรวจ OpenAPI ของ libopenapi-validator แล้ว — gofmt, vet, test และ `-race -count=3` (docker) ผ่าน; integration test ของ postgres ไม่ได้รัน

- [x] บทที่ 9 React Router (lessons/w2-09-react-router-product-detail.md): route /products/:id — npm test 8 กรณีและ build ผ่าน; ดู 4 URL กับ Go API ใน Edge headless (การคลิกและ Back ในเบราว์เซอร์ยังไม่ได้ลอง)
- [x] CI: .github/workflows/ci.yml (api: gofmt, vet, migrate, test -race กับ PostgreSQL 16; web: npm ci, test, build) — คำสั่งชุดเดียวกันรันผ่านใน docker (golang:1.25, node:24) รวม integration test ของ postgres; รันผ่านบน GitHub Actions ใน PR #3 (ขั้น lint เพิ่มภายหลัง — golangci-lint v2.15.0 และ oxlint: รันผ่านบน GitHub Actions ใน PR #7 ไม่ได้รันใน docker)
- [x] Security: .github/workflows/security.yml (govulncheck, npm audit, gitleaks; รันซ้ำทุกวันจันทร์); ปัก `toolchain go1.26.11` เพราะ go1.25.7 มีช่องโหว่ stdlib; เพิ่ม CodeQL (go, javascript-typescript, actions) เพราะ repo เป็น public แล้ว (รันผ่านบน GitHub Actions ใน PR #18 ไม่พบ alert); ยังไม่ใส่ dependency review (มี govulncheck และ npm audit อยู่แล้ว)

- [x] บทที่ 10 ตัดสต็อกแบบ atomic (lessons/w3-10-atomic-stock.md): Repository.ReserveStock (breaking change ของ interface) + contract test พร้อมกัน — gofmt, vet, test, integration test `-count=10` และ `-race -count=3` (docker + ฐานข้อมูล) ผ่าน
- [x] Refactor ตามกฎใหม่ใน CLAUDE.md (doc comment ทุกฟังก์ชัน + ห้าม nesting) ทั้ง api/ และ web/src (เพิ่ม web/src/abortable.ts) — ไม่เปลี่ยนพฤติกรรม: gofmt, vet, test, integration (DB_PORT 5433, `-count=10`), `-race -count=3` (docker + ฐานข้อมูล), npm test 9 กรณีและ build ผ่าน; ชื่อ test/subtest ตรงกับก่อน refactor ครบ 158 (+58 integration); โค้ดที่ยกมาในบทที่ 1, 2, 3, 5, 8, 9, 10 ยังเป็นแบบเก่า
- [x] ปรับดีไซน์ web/ ด้วย Tailwind CSS 4.3.5 + ฟอนต์ Noto Sans Thai (self-host) ตาม DESIGN.md — npm test 13 กรณีและ build ผ่าน; ถ่ายหน้าจอ headless ที่ 375/1280 px แล้ว; **ยังไม่ได้ตรวจ screen reader, Safari และการใช้คีย์บอร์ดอย่างเป็นระบบ**
- [x] scripts/dev.sh รัน database, API, web ด้วยคำสั่งเดียว — ทดสอบรุ่นปัจจุบันบน Windows (Git Bash) โดย stub docker; ยังไม่ได้ทดสอบกับ docker compose จริง, Ctrl+C จริง และ Linux
- [x] บทที่ 11 Login (lessons/w3-11-session-login.md): internal/auth + authtest, migration 0002, POST /users, POST /sessions, DELETE /sessions/current, GET /me, CSRF — gofmt, vet, lint, test, `-race -count=3` (docker + ฐานข้อมูล) ผ่าน; curl กับ memory store ผ่าน; ลองจากเบราว์เซอร์แล้วในบทที่ 12
- [x] บทที่ 12 หน้า Login ใน React (lessons/w3-12-react-login.md): /register, /login, logout, ผู้ใช้จาก GET /me — npm lint, test 42 กรณี, build ผ่าน; curl ผ่าน Vite proxy และ Chrome 158 + Edge 158 (headless, Playwright, memory store) ผ่าน; ไม่ได้แก้ api/ จึงไม่ได้รันชุดตรวจ Go; ยังไม่ได้ตรวจ Firefox, Safari, PostgreSQL store จากเบราว์เซอร์, screen reader
- [x] แก้ class ที่ติดกันใน ProductDetail.tsx (ราคาไม่หนาและไม่เป็นสี indigo)
- [x] จัดระเบียบ web/ (ไม่เปลี่ยนพฤติกรรม): เพิ่ม Prettier + ขั้น format:check ใน CI; แยก ProductListPage.tsx, StockBadge.tsx, errorMessage.ts, routerState.ts; เปลี่ยนชื่อ auth.tsx → AuthProvider.tsx, ProductDetail.tsx → ProductDetailPage.tsx — format:check, lint, test 61 กรณี (ชื่อเท่าเดิม), build ผ่านบนเครื่อง; ไม่ได้ลองในเบราว์เซอร์; รันผ่านบน GitHub Actions ใน PR #12
- [x] แยก web/src เป็น folder api/, products/, auth/, shared/ (ไม่เปลี่ยนพฤติกรรม) — format:check, lint, test 61 กรณี, build ผ่านบนเครื่อง; ไม่ได้ลองในเบราว์เซอร์
- [x] ย้าย test ของ web ไป web/tests/ (ตามคำขอผู้เรียน) — format:check, lint, test 61 กรณี, build ผ่านบนเครื่อง
- [x] บทที่ 13 ตะกร้าสินค้า (lessons/w3-13-cart.md): internal/cart + carttest, migration 0003, GET /cart, PUT/DELETE /cart/items/{id}, หน้า /cart และปุ่มในหน้าสินค้า — gofmt, vet, lint, test, integration `-count=10`, `-race -count=3` (docker + PostgreSQL ชั่วคราว), npm format:check/lint/test 71 กรณี/build, curl, Chrome 158 + Edge 158 (headless, memory store) ผ่าน; review โค้ดใน PR #15 และแก้ 4 ข้อแล้ว, ยังไม่ได้ตรวจ Firefox, Safari, เบราว์เซอร์กับ PostgreSQL store
- [x] บทที่ 14 Idempotency-Key (lessons/w3-14-idempotency-key.md): `Repository.CreateOnce` + contract test พร้อมกัน, migration 0004, header ใน POST /products, openapi.yaml — gofmt, vet, lint, test, integration `-count=10`, `-race -count=3` (docker + PostgreSQL ชั่วคราว), curl กับ memory store ผ่าน; ยังไม่ได้ลองกับเบราว์เซอร์หรือ Swagger UI
- [x] บทที่ 15 Structured Output (lessons/w4-15-structured-output.md): agent/ แปลงคำขอเป็น SearchPlan; CI job `agent` — ruff และ pytest 44 กรณีผ่านบนเครื่อง; **ไม่ได้เรียก Claude API จริง** (ไม่มี credential); CI รันผ่านบน GitHub Actions ใน PR #22
- [x] บทที่ 16 Tool Calling (lessons/w4-16-tool-calling.md): ตัวกรองราคาใน API, tool loop ใน agent/ — gofmt, vet, lint, test, integration `-count=10`, `-race -count=3` (docker + PostgreSQL ชั่วคราว), ruff, pytest 79 ผ่าน 1 skip, `search_tool` กับ Go API จริง (memory store); **ไม่ได้เรียก Claude API จริง**; CI รันผ่านบน GitHub Actions ใน PR #23
- [x] บทที่ 17 Streaming Chat (lessons/w4-17-streaming-chat.md): agent/ `server.py`, `session.py`, `chat_events.py`, `assistant.py` ใช้ `messages.stream`; web/ หน้า `/chat` — agent: ruff format/check, pytest 136 ผ่าน 1 skip; web: format:check, lint, tsc, vitest 110 กรณี, build ผ่านบนเครื่อง; Go API จริง (memory store) + `manual_fake_server.py` + Vite proxy ทดสอบด้วย `http.client`: เฟรมไหลทีละ ~0.15 วินาที, 401 ไม่มี cookie, 403 cross-site; แผนผ่าน review ของ Opus สองรอบ; **ไม่ได้เรียก Claude API จริง; ไม่ได้ดูหน้า `/chat` ในเบราว์เซอร์; ไม่ได้ทดสอบ screen reader; ไม่ได้แก้ api/ จึงไม่ได้รันชุดตรวจ Go; ยังไม่ได้ push (CI ยังไม่รัน)**; ยังไม่ได้ review โค้ด (รอหลังสร้าง PR หรือผู้เรียนสั่ง)

- [x] บทที่ 18 Retry, Rate Limit, Provider Adapter (lessons/w4-18-retry-ratelimit-adapter.md): agent/ `retry.py`, `ratelimit.py`, `LLMError` มี status/retry_after, `providers.anthropic_client` (SDK retry ปิด), `Retry-After` ใน 429 ของ `/chat` — ruff format/check, pytest 274 ผ่าน 1 skip บนเครื่อง; deadline ของ retry นับทั้งคำถาม (ผล review ของ Opus ใน PR #29 แก้ 5 ข้อแล้ว รอ review ซ้ำ); **ไม่ได้เรียก API จริง**
- [x] Exercise บทที่ 18 (แสดงเวลารอจาก `Retry-After` ใน `/chat`) และ Knowledge Check — Claude ใส่ใน web/ ตามคำขอผู้เรียน (9 ธ.ค. 2026); web: format:check, lint, vitest 125 กรณี, build ผ่านบนเครื่อง; **ไม่ได้ลองในเบราว์เซอร์**

- [x] บทที่ 19 MCP Server แบบอ่านอย่างเดียว (lessons/w5-19-mcp-readonly-server.md): `internal/mcpapi` (3 tool), `internal/cursor`, flag `-mcp-addr` — gofmt, vet, golangci-lint v2.15.0 (0 issues), `go test -count=1 ./...` ผ่าน; govulncheck ไม่พบช่องโหว่ที่เรียกใช้ (3 รายการใน x/crypto เดิม); curl กับ server จริง (memory store): tools/list, ค้นหา, limit=500 → isError, GET 405, Host แปลก 403, 0.0.0.0 ถูกปฏิเสธ; ผล review ของ Opus ใน PR #31 แก้แล้ว: เปิดพอร์ตทั้งสองก่อนรับงาน (`listenAll`) และปิดพร้อมกัน (`shutdownAll`), จับ panic ใน tool (SDK ไม่จับ จะทำให้ process ตาย), `OpenWorldHint: false`, แก้บทเรียนที่ว่า schema ไม่ผ่านเป็น protocol error (จริง ๆ เป็น tool error), test เข้มขึ้น, ห้าม `-mcp-addr` ใช้พอร์ตเดียวกับ `-addr` (Windows bind พอร์ตซ้ำได้ ไม่ได้ทดสอบจริง), log stack ของ panic; review ซ้ำแล้วไม่พบบั๊กใหม่; **ไม่ได้รัน `-race` และ integration test; ไม่ได้ลอง MCP Inspector หรือ host จริง**
- [x] Exercise บทที่ 19 (`list_in_stock_products`) และ Knowledge Check — Claude ใส่ใน api/ ตามคำขอผู้เรียน (9 ธ.ค. 2026)

- [x] บทที่ 20 Agent Token, Scope และ Cart Tools (lessons/w5-20-agent-token-cart-tools.md; branch `worktree-lesson-20-agent-token-cart-tools`): `auth/agent.go`, migration 0005, `POST`/`DELETE /agent-tokens`, bearer + scope check ใน `mcpapi`, tool `view_cart` และ `set_cart_quantity`, openapi.yaml, README, CONTEXT.md — gofmt, vet, golangci-lint v2.15.0 (0 issues), `go test -count=1 ./...`, integration test กับ PostgreSQL 16 (port 5433, migration 0005 ใช้กับ `marketplace_test` แล้ว) และ `-race -count=1` (docker + ฐานข้อมูล) ผ่าน; curl กับ server จริง (memory store): ไม่มี token 401, token แค่ `cart:read` เรียก `set_cart_quantity` ได้ tool error, token `cart:write` เพิ่มของแล้ว `GET /cart` เห็นเหมือนกัน, agent token เรียก `POST /agent-tokens` 401; **ไม่ได้รัน govulncheck, ไม่ได้ push (CI ยังไม่รัน), ยังไม่ได้ review โค้ด, ไม่ได้ลอง MCP Inspector/client จริง, ไม่ได้ลองกับ `-store postgres` ทั้งระบบ (ทดสอบ repository กับ PostgreSQL แล้ว)**
- [x] Exercise บทที่ 20 (`remove_from_cart`) และ Knowledge Check — Claude ใส่ใน api/ ตามคำขอผู้เรียน (9 ธ.ค. 2026; ครั้งแรกถูกระบบสิทธิ์ปฏิเสธ ผู้เรียนสั่งซ้ำ); gofmt, vet, golangci-lint (0 issues), `go test -count=1 ./...` ผ่าน; หลังเพิ่ม tool นี้รัน integration test บนเครื่อง (port 5433) และ `-race -count=1` ใน docker + ฐานข้อมูลซ้ำแล้ว ผ่านทุกแพ็กเกจ (ไม่ได้รัน `-count=10`)
- [x] ลอง Gemini จริงและหน้า `/chat` ตอนโดน 429 (9 ธ.ค. 2026, หลัง PR #29): Chrome headless, API/agent/Vite บนพอร์ตส่วนตัว 18080/18090/15173 (ไม่แตะ process ของผู้เรียน); Gemini ตอบถูกและเรียก tool ได้; log เห็น `model retry attempt=2 status=429 wait=0.9`; Gemini 429 ไม่มี `Retry-After` หรือ header limit; rate limit ของเราขึ้นข้อความ, นับถอยหลัง 44→41 วินาที, ปุ่มถามและลองใหม่ปิดแล้วเปิดเมื่อครบ; ไม่ได้ลอง Firefox, Safari, screen reader, Anthropic
- [x] แก้ backoff ของ 429 ที่ไม่มี `Retry-After` (branch `worktree-retry-429-floor`): full jitter รอแค่ 0.1–0.9 วินาที ลองครบ 3 ครั้งใน ~1 วินาที จึงเพิ่ม `RATE_LIMIT_FLOOR` 5 วินาที (`RetryPolicy.rate_limit_floor`) บวก jitter เดิม ใช้เฉพาะ 429 ที่ไม่มี header (รอ 5–6 แล้ว 5–7 วินาที); 503 และ `Retry-After` (สั้นหรือยาวกว่า floor ก็เชื่อ header) ไม่เปลี่ยน; กรณีแย่สุด 6+7 วินาทีอยู่ใน deadline 20 วินาทีเมื่อ call เร็ว (call ช้าหรือ tool round ก่อนหน้าใช้ deadline หมดได้ — มี test); หลัง sleep เรียก `on_retry` (ping) อีกครั้งก่อนส่ง request ที่เสียเงิน — ตรวจแบบพยายามที่สุด: การเขียนครั้งแรกหลังเบราว์เซอร์ปิดมักสำเร็จ (วิเคราะห์จาก TCP ไม่ได้ลองกับ socket จริง) เบราว์เซอร์ที่ปิดระหว่างรอจึงอาจถูกรู้ช้าไป 1 ครั้งเขียน หลังส่ง request ไปแล้ว; ทางแก้จริงคือ peek socket (ทำแล้วในรายการถัดไป); ผลของ review ใน PR #30 แก้แล้ว; ruff format/check และ pytest 280 ผ่าน 1 skip; ข้อแลกเปลี่ยน: คำถามที่โดน 429 ถือ slot (จาก 2) นานขึ้นเป็น ~11–13 วินาที ถ้าสองคนโดนพร้อมกัน คนอื่นได้ 503 ช่วงนั้น (floor 5 วินาทีใช้เฉพาะเมื่อ 429 ไม่มีคำใบ้เลย ทั้ง header และ body — Gemini จริงมีคำใบ้ใน body เสมอที่เจอ จึงยังไม่เคยเห็น floor ทำงานกับ Gemini จริง)
- [x] แก้ test countdown ที่ flaky (9 ธ.ค. 2026, branch `worktree-fix-countdown-flaky`): `web/tests/chat/rateLimit.test.tsx` "a rate limit shows the wait, counts down…" ล้มเป็นบางครั้งใน CI (ได้ "อีก 3" แทน "อีก 2") — ทำให้ล้มในเครื่องได้โดยรัน 8–12 process ขนาน: ก่อนแก้ล้มราว 3% (reviewer วัด 5 ใน 160); สาเหตุ **พิสูจน์แล้วด้วยตัวนับ timer**: reviewer ใส่ `vi.getTimerCount()` ใน test เดิม ทั้ง 3 ครั้งที่ล้มได้ "ก่อนเลื่อนเวลา 0 timer, หลังเลื่อน 1" คือ interval ถูกสร้างหลังการเลื่อนนาฬิกา — "3" แรกมาจาก render แรก ก่อนที่ passive effect ของ `useCountdown` (งานแยกของ Scheduler ของ React) จะเริ่ม interval และ test แซงหน้าได้บนเครื่องช้า; แก้ใน test อย่างเดียวด้วย `await vi.waitFor(() => expect(vi.getTimerCount()).toBe(1))` ก่อนเลื่อนเวลา (ไม่ใช้ `waitFor` ของ testing-library เพราะมัน `setInterval` ของตัวเองซึ่งถูก fake ด้วย นับเป็น timer ตัวที่ 2 — ลองแล้วล้ม; ไม่ใช้ `act` เปล่า ๆ เพราะอาศัยลำดับคิวภายในของ React); โค้ดจริงไม่ผิด (countdown นับจาก deadline ที่เริ่มเมื่อ effect รัน บันทึกไว้ใน JSDoc ของ `useCountdown`); หลังแก้ 0 ใน 160 ครั้งภายใต้โหลด 8 ขนาน (และ 0 ใน 176 กับตัวแก้ `act` ที่ reviewer วัด — ตัวนั้นไม่ได้ใช้แล้ว); npm format:check, lint, test 125 กรณี และ build ผ่านบนเครื่อง (รันหลังเปลี่ยนเป็น `vi.waitFor` แล้ว)
- [x] ปิด 3 เรื่องที่ค้างจาก PR #30 (9 ธ.ค. 2026, branch `worktree-retry-hints-eof`): (1) **อ่าน `retryDelay` จาก body** — วัดกับ Gemini จริง: limit คือ 15 request/นาที/model (free tier), body 429 เป็น JSON array 1 object, คำใบ้อยู่ที่ `error.details[]` แบบ `RetryInfo` (`"retryDelay": "4s"`), ไม่มี header; `parse_retry_delay` (รับเฉพาะ `[0-9]+[.ทศนิยม]s`; ตัวเลขยาวแค่ไหนก็อ่านเป็น "ยาวมาก" แล้ว retry ยอมแพ้ ไม่ตกไปใช้ floor; body เกิน 64 KiB ตัวอักษรไม่ parse (httpx อ่านทั้งก้อนมาแล้ว แค่ไม่แปลง JSON); ไม่เก็บ body ลง error) ใช้เฉพาะ 429 และเฉพาะเมื่อไม่มี `Retry-After`, บวก margin 1 วินาที (`RETRY_DELAY_MARGIN`) เพราะ Gemini ปัด `retryDelay` ลงเป็นวินาทีเต็ม — **สังเกตเห็นจริง**: message บอก "retry in 4.81s" แต่ `retryDelay` เป็น `"4s"`, และรอ <1 วินาทีจะมาเป็น `"0s"`; (2) **ตรวจ EOF จริง** — `peer_left` (`select` + `MSG_PEEK`) ก่อน ping ทั้งก่อนและหลัง sleep; test บน socket จริงล้มเมื่อปิด `peer_left` และผ่านเมื่อเปิด (ยืนยันบน Windows loopback ว่าการปิดแบบ FIN ไม่ทำให้การเขียน ping ล้ม, ปิดตอนยังมีข้อมูลค้างอ่านจะเป็น reset ซึ่งการเขียนเห็นเอง); (3) **ลอง Gemini จริง** — hint ที่เจอ 4, 30 และ 44 วินาที; รอตาม hint เป๊ะแล้วสำเร็จทั้ง 2 ครั้งที่วัด (30 → 200, 44 → 200); hint เกิน `MAX_RETRY_AFTER` 20 วินาทีทำให้ retry ยอมแพ้ทันที (ตามที่ออกแบบ เพื่อไม่ให้ถือ slot) ผู้ใช้จึงเห็น `model_error` ไม่ใช่ข้อความรอ; รอบที่ hint สั้น (~2 วินาที) retry 2 ครั้งใน 4 วินาทีแล้วยังโดน 429 — การปัด hint ลงเป็นวินาทีเต็มอธิบายได้ส่วนหนึ่ง (margin 1 วินาทีเพิ่มหลัง review) แต่ **ยังไม่ได้วัดซ้ำหลังเพิ่ม margin** จึงยังเป็นปัญหาเปิด (อีกสมมติฐาน: request ที่ถูกปฏิเสธนับรวมใน quota); `peer_left` สมมติว่า socket เป็น TCP ธรรมดา (SSLSocket ใช้ `recv` ที่มี flags ไม่ได้) และ client ไม่ปิดเฉพาะฝั่งส่งหลังส่ง request (HTTP/1.0 บางตัวที่ทำแบบนั้นจะเสีย retry) — เบราว์เซอร์และ Vite proxy ไม่ทำ, ใช้ `selectors` แทน `select.select` (fd ≥ 1024 บน Linux); `peer_left` คืน False (ไม่ใช่ "ไปแล้ว") เมื่อเปิด selector ไม่ได้เพราะ fd หมด; test ของ `peer_left` ใช้ TCP loopback จริง (ไม่ใช่ `socketpair` ซึ่งบน Linux เป็น AF_UNIX ที่ไม่มี reset) รัน 4 test ของ `peer_left` ใน container `python:3.13-slim` ผ่าน (โดย reviewer; ส่วนที่เหลือของชุด test บน Linux ดูจาก CI); ruff format/check และ pytest 319 ผ่าน 1 skip; ไม่ได้ลอง Anthropic

## In Progress
- [x] ลองหน้า `/chat` ในเบราว์เซอร์ + แก้สตริง `"null"` (9 ธ.ค. 2026, branch `worktree-chat-browser-check`): Edge headless (Playwright, ไม่ใช่เบราว์เซอร์แบบโต้ตอบของผู้เรียน) login ผ่านหน้าเว็บ → `/chat` กับ Go API (memory store) + agent (Gemini จริง) + Vite proxy; ถาม "หาหูฟังราคาไม่เกิน 2,000 บาท" และ "มีหูฟังอะไรบ้าง" ได้คำตอบถูก (2 และ 3 รายการ) ไม่มี alert; คำตอบแสดงเป็น plain text ตามออกแบบ (`**` เห็นตรง ๆ); ไม่ได้ลองปุ่ม Stop/ลองใหม่, 429, มือถือ, screen reader, Firefox/Safari; พิมพ์ argument จริง 4 คำถาม: `"null"` เกิด 2 ครั้ง (ภาษาไทยใช้ครบ 4 รอบ) — ผู้เรียนอนุมัติให้ผ่อนกฎ: `_to_satang` ใน `query.py` รับคำว่า `null` (ไม่สนตัวพิมพ์) เป็นไม่มีราคา, test ล้มก่อนแก้ 3 กรณีและผ่านหลังแก้, CONTEXT.md อัปเดต; ruff format/check และ pytest 219 ผ่าน 1 skip; ยังไม่ได้ review (รอหลังเปิด PR)
- [x] แก้ปัญหา Gemini ในหน้า `/chat` ตามคำขอผู้เรียน (9 ธ.ค. 2026): สาเหตุจริงคือโมเดลส่ง `min_price: "0"` แทน null แล้ว tool ตอบ "bad price" (ไม่ใช่จุลภาคอย่างที่เดาไว้ เพราะ `baht_to_satang` ตัดจุลภาคอยู่แล้ว) — `price_bounds` ถือว่า minimum เป็น 0 คือไม่มี minimum (maximum เป็น 0 ยังผิด), ปรับคำอธิบาย tool และ SYSTEM_PROMPT (ค้นก่อนถาม, ราคาที่ไม่ได้ระบุเป็น null, `in_stock_only` เฉพาะเมื่อขอ); ruff และ pytest 211 ผ่าน 1 skip (หลังแก้ผล review: maximum เป็น 0 ได้ข้อความ "maximum price must be above zero"); รัน Gemini จริง 3 ครั้งตอบถูกทั้งหมด; บางครั้งโมเดลยังส่งสตริง `"null"` (tool ปฏิเสธแล้วโมเดลแก้เอง); free tier ตอบ 429 เมื่อเรียกถี่; **ไม่ได้ลองหน้าเว็บในเบราว์เซอร์**
- [x] ตัวเลือก LLM ฟรี Ollama และ Gemini ใน agent/ ตามคำขอผู้เรียน (9 ธ.ค. 2026): `AGENT_PROVIDER`, `openai_compat.py` (แปลง Messages API ↔ OpenAI chat), `providers.py`; ruff และ pytest 96 ผ่าน 1 skip (mock transport); เรียก Gemini จริงแล้ว (`gemini-3.5-flash-lite`): `cli` ได้แผนค้นหาถูกต้อง และ tool loop (`answer` กับ catalog จำลอง) ได้คำตอบ — ต้องส่ง `thought_signature` ของ Gemini 3 กลับ และ `gemini-2.5-flash` ตอบ 404 กับ key ใหม่; Ollama (`qwen3:8b`) ลองจริงแล้วแค่ `cli` (แผนค้นหาถูกต้อง); tool loop บน Ollama ได้ `ReadTimeout` 120 วินาที (เครื่องช้า) จึงไม่รู้ผล และผู้เรียนถอน Ollama ออกแล้ว; `ask` กับ Go API จริงยังไม่ได้ลอง; โมเดลเล็กส่ง argument ของ tool ไม่คงที่ (บางครั้งไม่ใส่ราคา); Anthropic ยังเป็นค่าเริ่มต้น
- [x] Exercise บทที่ 17 (หนึ่งผู้ใช้ถามได้ทีละคำถาม, 429) — Claude ใส่ใน agent/ และ web/ ตามคำขอผู้เรียน (9 ธ.ค. 2026); ผลการรันอยู่ในรายการบทที่ 17 ด้านบน
- [x] Exercise บทที่ 16 (tool `get_product`) และ Knowledge Check — Claude ใส่ใน agent/ ตามคำขอผู้เรียน (9 ธ.ค. 2026)
- [x] Exercise บทที่ 15 (สกุลเงินอื่น) และเฉลย Knowledge Check — Claude ใส่ใน agent/ ตามคำขอผู้เรียน (9 ธ.ค. 2026); pytest ผ่าน
- [x] ภาษา ไทย/อังกฤษ และ dark mode ใน web/ ตามคำขอผู้เรียน (branch `web-i18n-darkmode`) — npm format/lint/test 83 กรณี/build ผ่าน; Edge headless ดูหน้ารายการ (light, dark) และ login (dark) แล้ว; การกดปุ่มในเบราว์เซอร์จริง, หน้าตะกร้าและหน้าสินค้ายังไม่ได้ดู
- [x] Exercise บทที่ 14 (header `Idempotent-Replayed: true`) — Claude ใส่ใน api/ ตามคำขอผู้เรียน (9 ธ.ค. 2026) พร้อมเฉลย Knowledge Check ในบทเรียน; gofmt, vet, lint, test, integration `-count=10`, `-race -count=3` (docker) ผ่าน
- [x] Exercise บทที่ 13 (จำกัด 20 รายการในตะกร้าแม้ส่งพร้อมกัน) — Claude ใส่ใน api/ และ web/ ตามคำขอผู้เรียน; gofmt, vet, lint, test, integration `-count=10`, `-race -count=3` (docker), npm format:check/lint/test 72 กรณี/build ผ่าน; ถอด lock แล้ว test ล้ม; ไม่ได้ลองในเบราว์เซอร์
- [x] Refactor โครงสร้าง api/ ตามคำขอผู้เรียน: แยก httpapi เป็น httpx, products, accounts; postgres.Repository เป็น ProductRepository; ลบ Service.CreateProduct; เพิ่ม Service.ReserveMany (ไม่มี endpoint); 422 ของคำค้นยาวเกินตอบ field `q` (เดิม `query`) — gofmt, vet, lint, test, `-race -count=3` (docker + ฐานข้อมูล) ผ่าน; ไม่ได้ลอง curl หรือเบราว์เซอร์; โค้ดและ path ที่ยกมาในบทเรียนยังเป็นแบบเก่า
- [x] Swagger UI ที่ `/docs` (flag `-docs`, checkpoint W2) — gofmt, vet, lint, test ผ่าน; Edge headless: CSS โหลดผ่าน SRI, endpoint ครบ, Try it out ของ GET /healthz ได้ 200 (login ผ่าน UI ยังไม่ได้ลอง); `-race` และ integration test ไม่ได้รัน
- [x] Exercise บทที่ 12 (กลับไปหน้าเดิมหลัง login) — Claude ใส่ใน web/ ตามคำขอผู้เรียน; npm lint, test 61 กรณีและ build ผ่าน; Chrome และ Edge กลับหน้าเดิมได้; ไปทางหน้าสมัครแล้วไม่จำหน้าเดิม
- [x] Exercise บทที่ 11 (POST /products ต้อง login) — Claude ใส่ใน api/ ตามคำขอผู้เรียน; gofmt, vet, lint, test, `-race -count=3` (docker + ฐานข้อมูล) และ curl กับ memory store ผ่าน
- [x] Exercise บทที่ 10 (ReserveMany ใน transaction) — Claude ใส่ใน api/ ตามคำขอผู้เรียน; integration `-count=10` และ `-race -count=3` ผ่าน
- [x] Exercise บทที่ 9 (เก็บคำค้นไว้ใน URL) — Claude ใส่ใน web/ ตามคำขอผู้เรียน; npm test 9 กรณีและ build ผ่าน
- [x] แก้ผล code review ของบทที่ 9: checkbox หลุดระหว่าง debounce (useEffectEvent), ลิงก์กลับเก็บคำค้นไว้, README ต้องใช้ Node 22.22, PROJECT_STATE เป็น LF — npm test 11 กรณีและ build ผ่าน; ยังไม่ได้ลองในเบราว์เซอร์
- [x] Exercise บทที่ 8 (ทุก status ใน openapi.yaml ต้องมี test) — Claude ใส่ใน api/ ตามคำขอผู้เรียน; gofmt, vet, test และ `-race -count=3` (docker) ผ่าน
- [x] Exercise บทที่ 7 (debounce 300 ms) — Claude ใส่ใน web/ ตามคำขอผู้เรียน (8 ธ.ค. 2026); test 4 กรณีและ build ผ่าน
- [x] Exercise บทที่ 1, 2, 4, 5 — Claude ใส่ใน api/ ตามคำขอผู้เรียน (8 ธ.ค. 2026); gofmt, vet, test และ `-race -count=3` (docker) ผ่าน; integration test ของ postgres ไม่ได้รัน

## Next
1. Learning Platform MVP (ทำตอนมี Buffer หรือเมื่อผู้เรียนขอ)

## Open Questions
- มีเครดิต Anthropic API และ key สำหรับลองเรียกจริงหรือยัง
- Payment Provider ที่เปิด Test Mode ให้บัญชีไทยได้ — ตรวจก่อน W7
- เวลาที่ผู้เรียนใช้จริงใน W1 เทียบกับ estimated_hours (21.5 ชม.)?
- เวลาเรียนจริงต่อสัปดาห์ 6 วันหรือน้อยกว่า (ถ้า 5 วัน งบเหลือ ~140 ชม. ต้องตัดเพิ่ม)

## Known Issues
- Agent token (บทที่ 20): ไม่มีหน้าเว็บและไม่มี `GET /agent-tokens` (ดูรายการไม่ได้ ต้องจำ `id` ถ้าทำหายก็เพิกถอนไม่ได้จน token หมดอายุ 30 วัน; ผู้รีวิว PR #34 ถามว่าควรเพิ่มในบทถัดไปไหม ยังไม่ตัดสิน), จำกัด 20 token ที่ยังไม่หมดอายุต่อผู้ใช้ (หลังรีวิว PR #34; แถวที่หมดอายุของผู้ใช้นั้นถูกลบตอนออก token ใหม่ แต่ของผู้ใช้ที่ไม่ออก token อีกยังค้างอยู่), `cart:write` อ่านตะกร้าได้ผ่านคำตอบของ tool เขียน (ตั้งใจ ระบุใน CONTEXT.md/openapi และมี test), ไม่มี rate limit และ audit log (W6), 401 ที่ไม่มี token ไม่มี `WWW-Authenticate`, `tools/list` โชว์ tool ที่ token ใช้ไม่ได้, ทุก request ของ MCP ค้นฐานข้อมูลหนึ่งครั้ง, agent เขียนลงตะกร้าใบเดียวกับที่คนเห็น; ต้องรัน `scripts/migrate.sh` (migration 0005) กับฐานข้อมูล dev เดิมก่อนใช้ `-store postgres`; expiry ที่ SDK เห็น (+1 นาที) ไม่ใช่วันหมดอายุจริง (Service ตรวจแล้วใน request เดียวกัน)
- MCP server: ไม่มี rate limit; ยังไม่ทราบว่า MCP client ตัวไหนรองรับ spec 2026-07-28 แบบ stateless (client ของ SDK เองคุยได้ ยืนยันใน test); SDK v1.9.1 เพิ่ม dependency ทางอ้อมหลายตัว (jsonschema-go, golang-jwt, x/oauth2, segmentio/encoding, x/time) ที่ยังไม่ได้ตรวจใบอนุญาต/ประวัติ
- govulncheck พบ GO-2026-5932/6354/6355 ใน golang.org/x/crypto v0.55.0 (โค้ดไม่เรียก); ตรวจว่ามีรุ่นที่แก้แล้วที่ใช้ได้กับ go directive ปัจจุบันหรือไม่
- agent/ เรียก Gemini จริงแล้ว (`gemini-3.5-flash-lite`, บทที่ 18: ตอบถูก, retry ทำงานกับ 429, Gemini ไม่ส่ง `Retry-After`) แต่ **ยังไม่เคยเรียก Anthropic จริง**: ไม่ยืนยันว่า request ถูกรับ, `Retry-After`/529 จริงเป็นอย่างไร, หรือ model แปลไทยถูก (กับ haiku โค้ดไม่ส่ง fallbacks เพราะเอกสาร SDK ว่าไม่มีผล)
- `price_satang` ไม่มี index
- assistant ขอหน้าถัดไปไม่ได้ และไม่ตรวจว่าราคาในคำตอบตรงกับผล tool
- ชื่อสินค้ามาจากผู้ใช้คนใดก็ได้ จึงใส่คำสั่งแฝงให้ model ได้
- คำตอบของ model พิมพ์ออกจอโดยไม่กรอง control character
- ฐานข้อมูล `marketplace_test` ใน container `api-db-1` มี migration ถึง 0005 แล้ว (ตรวจ 9 ธ.ค. 2026); ฐานข้อมูล dev `marketplace` ไม่ได้ตรวจ
- ชื่อสินค้าเป็นอังกฤษ คำค้นไทยจึงไม่เจอ
- chat server: ผู้ใช้หนึ่งคนได้ทีละคำถาม (429) แต่ไม่มี rate limit ต่อเวลา; กด Stop แล้วถามใหม่ทันทีอาจโดน 429 จน server รู้ว่า connection เก่าหลุด; test ของ 429 ไม่ได้พิสูจน์ race (ไม่ได้ยิงพร้อมกันจริง); ไม่มี deadline รวมต่อ request; เบราว์เซอร์ที่หลุดตอน model คิดเงียบ ๆ ยังเสียเงินจนถึง event ถัดไป (เพดาน `max_tokens` × `MAX_MODEL_CALLS`); `http.server` ไม่ทำมาให้ใช้บนอินเทอร์เน็ต; event จริงของ `claude-opus-5-5` และ Vite proxy กับ stream จริงยังไม่ยืนยัน (ทดสอบแค่กับ model ปลอม)
- chat server: ตอบปฏิเสธเร็ว (เช่น 413) โดยไม่อ่าน body ที่เหลือ อาจทำให้ client ได้ RST แทนที่จะเห็น status; ยอมรับได้เพราะ listen เฉพาะ loopback
- chat server: `allow_reuse_address=False` ทำให้ restart เร็ว ๆ บน Linux/macOS อาจขึ้น "Address already in use" ช่วง TIME_WAIT (ยอมรับ); ข้อความที่ stream ตรงกับ `final_text` เฉพาะเมื่อ model turn สุดท้ายมี text block เดียว (`final_text` ต่อ block ด้วย newline แต่ stream ไม่ต่อ)
- คำตอบที่ stream ยังไม่กรอง control/bidi character; `scripts/dev.sh` ยังไม่เปิด agent และยังมี comment เก่าว่า API ไม่มี auth; DESIGN.md ยังเขียนว่า light theme only
- CLAUDE.md ยังไม่พูดถึง agent/ (คำสั่งตรวจ, ภาษาของ comment) — รอผู้เรียนอนุมัติก่อนแก้
- security.yml ยังไม่ตรวจช่องโหว่ dependency ของ Python และ CodeQL ยังไม่รวม python
- key ที่หมดอายุไม่ถูกลบ ทั้งตาราง idempotency_keys และ memory store จึงโตไม่จำกัด และไม่จำกัดจำนวน key ต่อผู้ใช้
- อายุของ idempotency key ตัดสินจากนาฬิกาของ API ถ้ามีหลาย instance ที่นาฬิกาไม่ตรงกันจะตัดสินต่างกัน
- ต้องรัน `scripts/migrate.sh` (migration 0004) กับฐานข้อมูล dev เดิมก่อนใช้ `-store postgres`
- ตะกร้าไม่จองสต็อกและไม่เก็บราคา — checkout ต้องตรวจซ้ำ
- GET /cart เป็น N+1 และไม่ใช่ snapshot; สินค้าที่ถูกลบระหว่างตรวจกับบันทึก ตอบ 404 เฉพาะ PostgreSQL
- ตะกร้าไม่ sync ข้ามแท็บ
- บทที่ 13 ประมาณ 7 ชม. เกินงบ Cart ของ W3 (เหลือ 3 ชม.) จึงกิน Buffer
- ต้องรัน `scripts/migrate.sh` (migration 0003) กับฐานข้อมูล dev เดิมก่อนใช้ `-store postgres`
- เครื่องผู้เรียน (Windows) ไม่มี gcc → `go test -race` และ `scripts/verify.sh` ล้มที่ขั้น -race; รันในคอนเทนเนอร์ golang:1.26 แทน หรือติดตั้ง gcc
- พอร์ต 5432 บนเครื่องผู้เรียนถูก testpro-poc-db-1 ใช้ → รันด้วย `DB_PORT=5433 docker compose up -d db` และใช้ 5433 ใน DATABASE_URL
- ยังไม่ยืนยันว่า error ของ pgx ไม่เปิดเผยรหัสผ่านใน DSN
- ILIKE กับตัวอักษรนอก ASCII ขึ้นกับ locale ของ DB
- ไม่ทราบพฤติกรรม image postgres 18+ เรื่อง path ของ data volume — ตรวจก่อนอัปเกรด
- ชั่วโมง W1 (ประมาณการจาก estimated_hours): บทที่ 1–6 = 21.5 ชม. เทียบแผน 15 ชม. (ไม่รวม Platform 6 ชม. ที่ข้าม) → เกิน ~6.5 ชม.; **ยังไม่ทราบเวลาจริงที่ผู้เรียนใช้** (Open Question)
- **POST /products: ผู้ใช้ที่สมัครได้ทุกคนสร้างสินค้าได้ (ยังไม่มี authorization), ไม่มี rate limit และ idempotent เฉพาะเมื่อ client ส่ง Idempotency-Key** — ห้าม deploy
- **POST /users, POST /sessions ไม่มี rate limit** — เดารหัสได้ และ argon2 19 MiB ต่อครั้งทำให้หน่วยความจำหมดได้
- POST /users ตอบ 409 จึงเปิดเผยว่าอีเมลไหนสมัครแล้ว; ไม่มียืนยันอีเมล, ตรวจรหัสที่เคยรั่ว, เปลี่ยนรหัส, ออกจากทุกอุปกรณ์
- session หมดอายุไม่ถูกลบ; login ใหม่ไม่ยกเลิก session เก่า
- 401 ไม่มี header WWW-Authenticate
- cookie `Secure` บน `http://localhost` ใช้ได้ใน Chrome 158 และ Edge 158; **ยังไม่ได้ตรวจ Firefox และ Safari**
- เว็บไม่รู้ว่า logout หรือ session หมดอายุจากแท็บอื่นจนกว่าจะ reload
- `scripts/dev.sh` มี comment เก่าว่า API ยังไม่มี auth
- CLAUDE.md ยังบอกว่าทุก Repository ต้องผ่าน `catalog/repotest` (auth ใช้ `auth/authtest`) และยังไม่มีกฎ "ห้าม log อีเมล/รหัสผ่าน/token" — รอผู้เรียนอนุมัติก่อนแก้
- auth.ValidationError ซ้ำกับของ catalog (แยกออกเมื่อมี domain ที่สาม)
- ลำดับการเรียง id ใน Postgres ขึ้นกับ collation ของ DB ต่างจากการเทียบไบต์ของ Go ได้
- keyset เรียงด้วย id เท่านั้น (ยังเรียงตามราคา/ชื่อไม่ได้); ไม่มียอดรวมทั้งหมด (ตั้งใจ)
- contract test ตรวจเฉพาะ response: ฟิลด์เกินและข้อจำกัดของ request ยังไม่ถูกตรวจ
- libopenapi-validator ปักที่ 0.14.0 (ใหม่กว่านี้ต้อง Go 1.26); go directive ใน go.mod = 1.25.7
- ตรวจ unknown field ใน decode.go อิงข้อความ error ของ encoding/json (เปราะ; มี test จับ)
- Validate ยังไม่จำกัดค่าสูงสุดของ stock (price จำกัดแล้ว 100,000,000 สตางค์)
- ReserveStock เป็น atomic แล้ว แต่ **ห้ามเปิดผ่าน HTTP/MCP ก่อนมี auth และ Idempotency-Key ของ endpoint นั้น**
- Save (upsert) เขียน stock ทับได้ — ต้องคิดก่อนเพิ่ม endpoint แก้สินค้า

## File Map
| ไฟล์ | หน้าที่ |
|---|---|
| AGENT_READY_PROMPTS_v2.txt | ชุด Prompt ต้นทาง |
| ROADMAP.md | Roadmap, Cut List, Checkpoints, Portfolio Checklist |
| PROJECT_STATE.md | สถานะโปรเจกต์ (ไฟล์นี้) |
| README.md | ภาพรวม วิธีรันและทดสอบ |
| CONTEXT.md | คำศัพท์ กฎของโดเมน ขอบเขตแพ็กเกจ |
| CLAUDE.md | กติกาสำหรับ Claude Code |
| lessons/w1-01-go-fundamentals.md | บทที่ 1 |
| lessons/w1-02-context-and-http.md | บทที่ 2 |
| lessons/w1-03-postgresql-pgx.md | บทที่ 3 |
| lessons/w1-04-post-products-validation-openapi.md | บทที่ 4 |
| lessons/w1-05-pagination.md | บทที่ 5 |
| lessons/w1-06-week1-wrapup.md | บทที่ 6 |
| api/scripts/verify.sh | ตรวจรวม: gofmt, vet, test -race, (+ฐานข้อมูล) แยก PASS/FAIL/SKIP |
| web/ | React + TypeScript (Vite): รายการและรายละเอียดสินค้า, สมัคร, login |
| DESIGN.md | กติกาดีไซน์ของ web/ (สี ฟอนต์ layout accessibility) |
| lessons/w2-07-react-product-list.md | บทที่ 7 |
| lessons/w2-08-openapi-contract-test.md | บทที่ 8 |
| lessons/w2-09-react-router-product-detail.md | บทที่ 9 |
| .github/workflows/ci.yml | GitHub Actions: ตรวจ api/ และ web/ เมื่อมี PR หรือ push เข้า main |
| .github/workflows/security.yml | ตรวจช่องโหว่ dependency/stdlib, secret ที่หลุดใน git และ CodeQL |
| lessons/w3-10-atomic-stock.md | บทที่ 10 |
| lessons/w3-11-session-login.md | บทที่ 11 |
| lessons/w3-12-react-login.md | บทที่ 12 |
| lessons/w3-13-cart.md | บทที่ 13 |
| lessons/w3-14-idempotency-key.md | บทที่ 14 |
| lessons/w4-15-structured-output.md | บทที่ 15 |
| lessons/w4-16-tool-calling.md | บทที่ 16 |
| lessons/w4-17-streaming-chat.md | บทที่ 17 |
| lessons/w4-18-retry-ratelimit-adapter.md | บทที่ 18 |
| lessons/w5-19-mcp-readonly-server.md | บทที่ 19 |
| lessons/w5-20-agent-token-cart-tools.md | บทที่ 20 |
| api/internal/mcpapi/, api/internal/cursor/ | MCP adapter (tool ↔ Service, bearer check, scope check); cursor ที่ REST และ MCP ใช้ร่วมกัน |
| agent/ | Python: SearchPlan, assistant ที่ค้นสินค้าผ่าน tool calling และ chat server (`server.py`, `session.py`, `chat_events.py`) |
| web/src/chat/, web/src/api/chat.ts | หน้า `/chat`: อ่าน stream, state, ข้อความ error |
| api/internal/cart/ | ตะกร้า: Service, Repository; carttest = contract suite |
| web/src/cart/ | หน้าตะกร้า, ปุ่มใส่ตะกร้า, useCart |
| web/src/auth/ | สถานะ login, หน้าสมัคร/login, เมนูผู้ใช้, ข้อความ error |
| web/tests/ | test ของ web (โครง folder ตาม web/src) และ test-utils.tsx |
| api/internal/auth/ | user, รหัสผ่าน, session, agent token + scope; authtest = contract suite |
| api/openapi.yaml | สัญญา REST API (OpenAPI 3.1.0) |
| api/internal/postgres/ | PostgresRepository (pgx), escape LIKE, integration test |
| api/internal/catalog/repotest/ | contract suite ที่ทุก Repository ต้องผ่าน |
| api/migrations/, api/scripts/ | migration SQL, migrate.sh, seed, init-test-db |
| api/docker-compose.yml | PostgreSQL 16 สำหรับพัฒนา |
| api/cmd/api/ | HTTP server (main.go: timeouts, graceful shutdown) |
| api/internal/httpapi/ | REST adapter: ต่อ route, middleware, tests ระดับ API; `products/`, `accounts/`, `carts/` = handler ตาม domain; `httpx/` = Problem Details, decode, error mapping |
| api/ | Go module ของ Capstone (`github.com/ijames123456/marketplace/api`) |
| api/internal/catalog/ | Domain สินค้า: Service ที่ REST และ MCP จะใช้ร่วมกัน |
