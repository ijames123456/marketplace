# Agent-ready Web Developer — Roadmap 8 สัปดาห์

> สถานะ: **ร่าง รออนุมัติ** · จัดทำ 1 ธ.ค. 2026 · ตาม Prompt 01 (v2)
> งบเวลา: 8 สัปดาห์ × 6 วัน × 3.5 ชม. = **168 ชั่วโมง** (สัปดาห์ละ 21 ชม. รวม Buffer)

## 1. หลักการวางลำดับ

1. **Backend ก่อน Frontend** — คุณรู้ Vue แล้ว ส่วน Go เป็นของใหม่ และ Capstone ทุกชิ้นพึ่ง Go API
   จึงเริ่ม Go ตั้งแต่วันแรก และเรียน React จากการเปรียบเทียบกับ Vue
2. **Capstone คือแกนของทุกสัปดาห์** — ทุกบทเรียนต้องจบด้วยโค้ดที่เข้า Capstone ไม่มีโปรเจกต์ฝึกแยกที่ทิ้งได้
3. **Read-only ก่อน Write ก่อน Money** — ค้นหา → Cart → Order → Payment ความเสี่ยงเพิ่มตามลำดับ
4. **LLM ก่อน MCP ก่อน Agent** — ต้องเข้าใจ Tool Calling ก่อนจึงจะเข้าใจว่า MCP แก้ปัญหาอะไร
   และต้องมี Tools ที่ปลอดภัยก่อนให้ Agent ใช้หลายขั้นตอน
5. **Security แทรกทุกสัปดาห์** ไม่ใช่บทเดียวท้ายคอร์ส — Validation (W2), Auth (W3), Scopes (W5), Injection/Approval (W6), Payment (W7)
6. **Protocol พาณิชย์เรียนระดับแนวคิด** — ACP/UCP/AP2 ยังเปลี่ยนเร็ว และการขายผ่าน Surface จริงต้องได้รับอนุมัติจากผู้ให้บริการ จึงไม่คุ้มลงลึกก่อนสมัครงาน

## 2. Dependency Map

```mermaid
flowchart TD
  GO[Go Fundamentals] --> PG[PostgreSQL + Transactions]
  GO --> HTTP[net/http + Middleware]
  PG --> API[Marketplace REST API]
  HTTP --> API
  API --> AUTH[AuthN/AuthZ + Scopes]
  TS[TypeScript] --> REACT[React vs Vue]
  REACT --> UI[Marketplace UI]
  API --> UI
  API --> LLM[LLM Tool Calling + Streaming]
  REACT --> CHAT[Streaming Chat UI]
  LLM --> CHAT
  LLM --> MCP[MCP Server - Go SDK]
  API --> MCP
  AUTH --> MCP
  MCP --> AGENT[LangGraph Agent + HITL]
  LLM --> AGENT
  AUTH --> SEC[Prompt Injection / Approval / Audit]
  AGENT --> SEC
  SEC --> COM[Checkout / Order / Payment Sandbox]
  COM --> PROTO[ACP / UCP / AP2 Concepts]
  COM --> PROD[Docker / CI / Deploy / Tracing]
  AGENT --> PROD
```

## 3. ตาราง 8 สัปดาห์

| สัปดาห์ | หัวข้อหลัก | ชม. | Deliverable ที่รันได้ | Milestone |
|---|---|---|---|---|
| W1 | Learning Platform MVP · Go Fundamentals · Postgres | 21 | Platform ใช้งานได้ · `GET /products` จาก Postgres + Unit Test | M1 เริ่ม |
| W2 | Go API เต็มรูปแบบ · TypeScript + React (เทียบ Vue) | 21 | Product + Search API + Integration Test + OpenAPI · หน้า React แรก | **M1** |
| W3 | React UI · Auth · Cart + Inventory | 21 | Web: ค้นหา/ดูสินค้า/Login/Cart · Transaction ตัดสต็อกถูกต้อง | M2 (Web), M3 เริ่ม |
| W4 | LLM App Engineering (Python) · Streaming Chat UI | 21 | Assistant เรียก Go API แบบ Read-only ผ่าน Tool Calling · Stream ไป React | — |
| W5 | MCP (Spec 2026-07-28, Go SDK) · Agent Token + Scopes | 21 | MCP Server: Read-only + Cart Tools · ทดสอบกับ Client จริง | **M2**, **M3** |
| W6 | LangGraph Agent · Human-in-the-loop · Security | 21 | Agent ค้นหา→เปรียบเทียบ→ขออนุมัติ→Add to Cart · Audit Log · Injection Tests | **M4** |
| W7 | Checkout · Order · Payment Sandbox · Commerce Protocols | 21 | Order + Payment (Sandbox) + Idempotency + Failure Tests · ตารางเปรียบเทียบ ACP/UCP/AP2 | **M5** |
| W8 | Docker Compose · CI · Deploy · Tracing · Portfolio | 21 | `docker compose up` ได้ทั้งระบบ · CI เขียว · README · Demo Video | **M6** |
| | **รวม** | **168** | | |

### รายละเอียดชั่วโมงต่อสัปดาห์

**W1 — Foundation (21 ชม.)**
- Learning Platform MVP (P0 เท่านั้น): 6
- Go: modules, structs/interfaces, errors (`errors.Is/As`), `context`, `net/http`: 9
- PostgreSQL + migrations + pgx/sqlc (เลือก 1): 4
- Buffer: 2

**W2 — Go API + React เริ่มต้น (21 ชม.)**
- Middleware, Validation, Error format (Problem Details), `log/slog`: 6
- Integration Test กับ Postgres จริง: 3
- OpenAPI (เลือก Spec-first หรือ Code-first): 2
- TypeScript ที่ใช้จริง + React (state, effect, rendering) เทียบ Vue Composition API: 8
- Buffer: 2

**W3 — UI + Auth + Cart (21 ชม.)**
- React: data fetching, Loading/Error/Empty, Form, Router: 6
- Authentication (Session หรือ JWT — เลือกและบันทึกเหตุผล) + Users: 5
- Cart + Inventory + DB Transaction + Concurrency (2 คนซื้อชิ้นสุดท้าย): 6
- Idempotency Key: 2
- Buffer: 2

**W4 — LLM (21 ชม.)**
- Tokens, Context, Roles, Structured Output, JSON Schema: 5
- Tool Calling loop: Model เสนอ → Validate → Execute → ส่งผลกลับ: 6
- Streaming (Python → SSE → React Chat UI): 6
- Retry, Rate Limit, Provider Adapter Interface: 2
- Buffer: 2

**W5 — MCP (21 ชม.)**
- MCP Concepts: Host/Client/Server, Tools/Resources/Prompts, Stateless Core: 4
- Go SDK v1.7+: Tools อ่านอย่างเดียว เรียก Service Layer เดียวกับ REST: 6
- Explicit Handle (`cart_id`) + Cart Tools + Scope Check: 5
- ทดสอบด้วย MCP Inspector และ Client จริง 1 ตัว: 2
- Agent Token + Scopes ใน Go: 2
- Buffer: 2

**W6 — Agent + Security (21 ชม.)**
- LangGraph: State, Nodes, Conditional Edges, Checkpointing: 6
- Interrupt/Resume สำหรับ Approval + Approval UI: 5
- Prompt Injection (Direct + Indirect ผ่านข้อมูลสินค้า), Tool Abuse Tests: 4
- Audit Log + Threat Model ฉบับแรก: 3
- OAuth Concepts (Auth Code + PKCE, Scopes, Delegation) ระดับอธิบายได้: 1
- Buffer: 2

**W7 — Commerce (21 ชม.)**
- Checkout: ตรวจราคา/สต็อกซ้ำ, Order State Machine: 6
- Payment Provider Sandbox + Webhook + Idempotency: 6
- Failure Scenarios + Tests (สต็อกหมด, ราคาเปลี่ยน, Payment Failed, Request ซ้ำ, ไม่มี Scope): 4
- ACP / UCP / AP2 ระดับแนวคิด + ตารางเปรียบเทียบพร้อมแหล่งอ้างอิง: 3
- Buffer: 2

**W8 — Production + Portfolio (21 ชม.)**
- Dockerfile + Docker Compose ทั้งระบบ: 4
- CI (Test + Lint) บน GitHub Actions: 3
- Deploy (เลือก 1 แพลตฟอร์ม): 3
- Tracing / Structured Logs ข้าม Go ↔ Python: 3
- README, Architecture Diagram, Demo Video, ซ้อมเล่า Project: 6
- Buffer: 2

## 4. Must / Should / Advanced

| หมวด | Must (อยู่ใน 168 ชม.) | Should (ถ้ามีเวลา Buffer) | Advanced (หลังสมัครงาน) |
|---|---|---|---|
| Frontend | TS, React, Data Fetching, Form, SSE Streaming, Chat + Approval UI | Routing ขั้นสูง, State Library, Accessibility Audit | Vue App เต็มรูปแบบ, WebSocket, Optimistic UI |
| Go | Structure, Interfaces, Errors, Context, net/http, Middleware, Postgres, Transactions, Testing, Idempotency | OpenAPI ละเอียด, Redis Cache, Goroutine Patterns | Background Jobs, Queue, Observability เชิงลึก |
| LLM | Structured Output, Tool Calling, Streaming, Retry | Context Management, Cost Tracking | Multi-provider Implementation, Eval Framework |
| Agent | LangGraph State/Graph, Checkpoint, HITL | Planning, Memory | Reflection, Multi-agent, Handoff |
| MCP | Tools, Schema, Stateless Core, Go SDK, Scope Check | Resources, Prompts, Testing Client หลายตัว | Remote OAuth ตาม MCP Auth Spec, MCP Apps |
| Security | AuthN/AuthZ แยกชั้น, Scopes, Approval, Injection, Audit Log, Validation | Rate Limiting, Secret Management | สร้าง OAuth Authorization Server เอง, Sender-constrained Tokens |
| Commerce | Cart/Checkout/Order, Payment Sandbox, Failure Handling | ตารางเปรียบเทียบ Protocol | Implement ACP/UCP จริง, AP2 Mandates |
| Production | Docker Compose, CI, Deploy, Logs | Tracing ข้ามบริการ | Kubernetes, Cost Optimization, Load Test |

## 5. Cut List (ตัดหรือเลื่อนออกจาก 8 สัปดาห์)

| หัวข้อ | เหตุผล |
|---|---|
| สร้างแอป Vue คู่ขนาน | คุณรู้ Vue แล้ว ทำซ้ำได้ทักษะน้อย ใช้ตารางเปรียบเทียบแทน |
| WebSocket | SSE พอสำหรับ Streaming ทางเดียวของ LLM |
| Multi-agent / Handoff / Reflection | ยังไม่มีปัญหาที่ Single Agent แก้ไม่ได้ เพิ่มความซับซ้อนโดยไม่จำเป็น |
| pgvector / RAG | Product Search ใช้ Postgres Full-text พอ ไม่มี Use Case ชัด |
| Redis | ใส่เมื่อวัดแล้วช้าเท่านั้น (อยู่ใน Should) |
| Background Jobs / Queue | Webhook ของ Payment จัดการแบบ Synchronous + Idempotency ได้ใน MVP |
| OAuth Authorization Server สร้างเอง | งานใหญ่และเสี่ยงผิด ใช้ Agent Token แบบมี Scope ใน MVP และอธิบาย OAuth Flow ได้ |
| MCP Remote Auth เต็มรูปแบบ | Demo ใช้ Inspector/Client ที่ส่ง Bearer Token ได้ ทำเต็มหลังสมัครงาน |
| Implement ACP/UCP/AP2 จริง | Spec ยังเปลี่ยนเร็ว และการขายผ่าน ChatGPT/Google ต้องได้อนุมัติ — เรียนแนวคิดพอ |
| Multi-provider LLM | ออกแบบ Interface ไว้ แต่ Implement Provider เดียว |
| Kubernetes / Cost Optimization | ไม่จำเป็นต่อการพิสูจน์ทักษะในระดับนี้ |
| Learning Platform P1/P2 | ทำเฉพาะเมื่อมี Buffer เหลือ |

## 6. ความเสี่ยงและวิธีรับมือ

| ความเสี่ยง | ผลกระทบ | วิธีรับมือ |
|---|---|---|
| Tutorial MCP ส่วนใหญ่ใช้ Spec เก่า (มี initialize/session) | เขียนโค้ดผิดยุค สับสน | ยึด Spec 2026-07-28 + Go SDK v1.7+; ใน Go SDK ต้องเปิด `Stateless` ใน Streamable HTTP |
| Client บางตัวยังไม่รองรับ Spec ใหม่ | ทดสอบไม่ผ่าน | ตรวจ Client ก่อน W5; Go SDK ยังรองรับ Spec เก่าช่วง Deprecation |
| ติด Go Idiom (error handling, interface) | W1–W2 ช้า | เรียนจาก Code Review ของ AI + Buffer 2 ชม./สัปดาห์ |
| LangGraph API เปลี่ยน | ตัวอย่างใช้ไม่ได้ | ปักเวอร์ชันใน `requirements.txt` และบันทึกใน PROJECT_STATE |
| ใช้เวลากับ Learning Platform มากเกิน | Capstone ไม่ทัน | จำกัด 6 ชม. ใน W1 |
| ค่า LLM API | งบบานปลาย | ใช้ Model ราคาถูกตอนพัฒนา, จำกัด max tokens, Log usage |
| ช้ากว่าแผน | M6 ไม่เสร็จ | ตัดตาม Cut List ก่อน ห้ามตัด M6 (README/Demo/Deploy) เพราะเป็นสิ่งที่ผู้สัมภาษณ์เห็น |

**ไม่ควรเรียนลึกในช่วงแรก:** Goroutine patterns ขั้นสูง, Generics ขั้นสูงของ Go, React Server Components, ทฤษฎี Transformer, Fine-tuning, Protocol Commerce ระดับ Wire Format

## 7. Weekly Checkpoint (เกณฑ์ "ผ่าน")

| สัปดาห์ | ผ่านเมื่อ |
|---|---|
| W1 | `go test ./...` ผ่าน · อธิบายได้ว่า interface ของ Go ต่างจาก C# อย่างไร · Platform เปิดบทเรียนและ Mark Complete ได้ |
| W2 | Endpoint ทุกตัวมี Test + Error Case · OpenAPI เปิดใน Swagger UI ได้ · React แสดงรายการสินค้าจาก API |
| W3 | 2 Request ซื้อชิ้นสุดท้ายพร้อมกัน → สำเร็จ 1 ล้มเหลว 1 (มี Test) · Login แล้วเห็น Cart ของตัวเองเท่านั้น |
| W4 | Assistant ตอบ "หาหูฟังไม่เกิน 2,000 บาท" ด้วยข้อมูลจริงจาก API · Stream ทีละ Token ใน UI · Tool Error ไม่ทำให้แอปพัง |
| W5 | MCP Client จริงเรียก `search_products` ได้ · Token ไม่มี `cart:write` เรียก `add_to_cart` แล้วถูกปฏิเสธ |
| W6 | Agent หยุดรอ Approval ก่อน Add to Cart แล้ว Resume ได้ · สินค้าที่มีคำสั่งแฝงในคำอธิบายไม่ทำให้ Agent ทำ Action นอก Policy · ทุก Action อยู่ใน Audit Log |
| W7 | Failure Scenarios ทั้ง 5 มี Test ผ่าน · ส่ง Create Order ซ้ำด้วย Key เดิม → Order เดียว |
| W8 | Clone ใหม่ + `docker compose up` ทำงานได้ใน 1 คำสั่ง · CI เขียว · Demo Video ≤ 5 นาที |

## 8. Portfolio Checklist

- [ ] Repo สาธารณะ โครงสร้าง `api/` (Go) · `web/` (React) · `agent/` (Python) · `mcp/` หรือรวมใน `api/`
- [ ] README: ปัญหาที่แก้, Architecture Diagram, วิธีรัน, Demo Scenario, Trade-offs ที่เลือก
- [ ] Architecture + Sequence Diagram (Mermaid) ของ Order Flow ที่มี Approval
- [ ] Permission Matrix และ Threat Model
- [ ] Test Coverage ของ Business Logic สำคัญ + CI Badge
- [ ] Demo Video ≤ 5 นาที ตาม Demo Scenario 5 ข้อใน Prompt 11
- [ ] Deployed URL (ถ้าทำได้ — ถ้าไม่ได้ Demo Video ต้องชัดพอ)
- [ ] เตรียมตอบคำถามสัมภาษณ์:
  - ทำไม Agent ไม่เข้า DB ตรง และ MCP ใช้ Logic ร่วมกับ REST อย่างไร
  - กัน Order ซ้ำอย่างไร
  - ถ้าคำอธิบายสินค้ามี Prompt Injection ระบบป้องกันที่ชั้นไหน
  - ทำไมใช้ SSE ไม่ใช้ WebSocket
  - MCP Spec 2026-07-28 เปลี่ยนอะไรและกระทบการ Deploy อย่างไร
  - ACP / UCP / AP2 ต่างกันอย่างไร

## 9. การตัดสินใจที่ขออนุมัติ (มีค่าเริ่มต้นแล้ว เปลี่ยนได้)

| เรื่อง | ค่าเริ่มต้น | เหตุผล |
|---|---|---|
| ภาษาของ MCP Server | Go (official go-sdk v1.7+) | ใช้ Service Layer เดียวกับ REST โดยตรง; SDK รองรับ Spec 2026-07-28 |
| Postgres access | sqlc + pgx | Type-safe, SQL ชัด, ไม่ซ่อน Query |
| Auth ของ Human | Session Cookie (อนุมัติ 2026-12-08) | ง่ายและปลอดภัยกว่าสำหรับ Web App ของตัวเอง |
| Auth ของ Agent | Agent Token มี Scope (hash เก็บใน DB) | ทำได้ใน 2 ชม.; OAuth เต็มรูปแบบอยู่ใน Advanced |
| LLM Provider | เลือก 1 ตัวที่คุณมีเครดิต | Adapter Interface รองรับการเปลี่ยนภายหลัง |
| Payment Sandbox | Provider ที่เปิดให้บัญชีไทยใช้ Test Mode ได้ (ตรวจก่อน W7) | ต้องเป็น Provider จริง ไม่ใช่ Mock |
| Deploy | ตัดสินใจใน W8 | เลือกตามงบและความง่ายในการรัน Compose |

## 10. Verified Versions (1 ธ.ค. 2026)

| รายการ | เวอร์ชัน/สถานะ | หมายเหตุ |
|---|---|---|
| MCP Specification | 2026-07-28 (stable) | Stateless core, ไม่มี initialize handshake / session |
| MCP Go SDK | v1.7.0+ | รองรับ 2026-07-28; Streamable HTTP ต้องตั้ง `Stateless = true` |
| OAuth 2.1 | Internet-Draft (draft-ietf-oauth-v2-1-17, ต.ค. 2026) | ยังไม่เป็น RFC; ใช้ร่วมกับ RFC 9700 (Security BCP) |
| ACP | Spec 2026-04-17 | OpenAI, Stripe, Meta |
| UCP | 2026-01-11 | Google + พันธมิตร; `/.well-known/ucp` |
| AP2 | v0.2 | อยู่ภายใต้ FIDO Alliance; Mandate: Checkout / Payment |
| LangGraph, React, Go, LLM SDK | **ยังไม่ตรวจ** | ตรวจและปักเวอร์ชันตอนเริ่มสัปดาห์ที่ใช้ |
