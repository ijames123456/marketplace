---
id: w4-17-streaming-chat
phase: llm
week: 4
title: "Streaming: ส่งคำตอบของ Assistant ไป React ทีละ token"
tier: must
estimated_hours: 6
prerequisites: [w4-16-tool-calling, w3-12-react-login, w3-11-session-login]
capstone_milestone: M4
outcome: "หน้า /chat แสดงคำตอบทีละช่วง; Stop ได้; tool error ไม่ทำให้แอปพัง; test offline ผ่าน"
tested_with: "Python 3.12.1 (uv 0.7.14) · anthropic 1.17.0 · Node 24 · Vite 8 · Go 1.27.4 (memory store) · เรียก Claude API จริง: ไม่ได้ทดสอบ"
last_verified: 2026-12-09
---

# บทที่ 17 — Streaming Chat

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| agent: ruff format/check, pytest (136 ผ่าน, 1 skip) | ✅ |
| web: format:check, lint, tsc, vitest 110 กรณี, build | ✅ |
| Go API จริง (memory store) + `manual_fake_server.py` + Vite proxy: register, login, `POST /agent/chat` ด้วย Python `http.client` — เฟรมมาทีละ ~0.15 วินาที; ไม่มี cookie = 401; `Sec-Fetch-Site: cross-site` = 403 | ✅ |
| เรียก Claude API จริง (event ที่ `claude-opus-5-5` ส่ง, thinking, fallback) | ⏭️ ไม่ได้ทดสอบ (ไม่มี credential) |
| ดูหน้า `/chat` ในเบราว์เซอร์จริง, screen reader | ⏭️ ไม่ได้ทดสอบ |
| CI บน GitHub Actions | ⏭️ ยังไม่ได้ push |
| `api/` | ไม่มีการเปลี่ยน จึงไม่ได้รันชุดตรวจ Go และ `openapi.yaml` ไม่เปลี่ยน |

## 1. Learning Objectives

- อธิบาย Server-Sent Events (SSE) และเหตุที่ใช้ `fetch` + POST แทน `EventSource`
- ทำให้ tool loop จากบทที่ 16 ส่งข้อความออกมาระหว่างที่ model เขียน
- ปิดการเชื่อมต่อกับ model เมื่อผู้ใช้ปิดแท็บหรือกด Stop
- อ่าน stream ใน React ด้วย `ReadableStream` และ `AbortController`
- ป้องกัน endpoint ที่ "เสียเงินทุกครั้งที่ถูกเรียก"

## 2. ปัญหา

บทที่ 16 รอให้ model เขียนจบก่อนจึงพิมพ์ ถ้า model คิดและเรียก tool สองรอบ ผู้ใช้เห็นหน้าว่างหลายวินาที Streaming ส่งทีละช่วงแทน

เทียบ Vue: เหมือนอ่าน `ref` ที่ถูก `+=` ทีละนิด ต่างกันที่ข้อมูลมาจาก network ไม่ใช่จาก event ในหน้า

```
เบราว์เซอร์ ──POST /agent/chat──▶ Vite proxy ──▶ agent (Python) ──stream──▶ Claude
     ▲                                              │  └─ tool: GET /products ▶ Go API
     └────── data: {"type":"text",...}\n\n ◀────────┘
                      ตรวจ session: GET /me ▶ Go API
```

## 3. รันก่อน

ไม่มี key ก็ลองได้ ใช้ model ปลอมที่ค่อย ๆ พิมพ์:

```powershell
# terminal 1
cd api; go run ./cmd/api
# terminal 2
cd agent; uv sync; uv run python tests/manual_fake_server.py
# terminal 3
cd web; npm run dev
```

เปิด <http://localhost:5173> สมัคร, login, กดลิงก์ "ผู้ช่วย" แล้วถาม ดูแท็บ Network: คำตอบเป็น `text/event-stream`

ของจริง (มีค่าใช้จ่าย, ผู้เขียนยังไม่ได้ลอง): ตั้ง `ANTHROPIC_API_KEY` แล้วรัน `uv run python -m marketplace_agent.server` แทนสคริปต์ปลอม

## 4. SSE: ทำไม POST + fetch

| ทางเลือก | ปัญหา |
|---|---|
| WebSocket | เกินจำเป็น: ข้อมูลไหลทางเดียว |
| `EventSource` | ส่งได้แค่ GET ส่ง body และ header เองไม่ได้ |
| `fetch` + POST + อ่าน `res.body` | ✅ ใช้รูปแบบ SSE (`data: ...\n\n`) แต่ควบคุมเองได้ |

เฟรมหนึ่งอัน = หนึ่งบรรทัด `data:` ตามด้วยบรรทัดว่าง `json.dumps` ทำให้ `\n` ในข้อความกลายเป็น `\\n` ข้อความจึงปิดเฟรมก่อนเวลาไม่ได้ (`test_a_frame_is_one_line`)

## 5. โปรโตคอล

| event | แปลว่า |
|---|---|
| `{"type":"text","text":"…"}` | ข้อความที่เพิ่มมา |
| `{"type":"reset"}` | ล้างคำตอบที่แสดงอยู่ (ดูหัวข้อ 7) |
| `{"type":"tool","name":"…","ok":true}` | tool หนึ่งครั้งจบแล้ว **ไม่มี input** เพราะ input มีคำของผู้ใช้ |
| `{"type":"done"}` / `{"type":"error","code":"…"}` | จบ มีอย่างใดอย่างหนึ่งเสมอ และเป็นอันสุดท้าย |
| `: ping` | ไม่มีข้อมูล มีไว้ให้การเขียนล้มเมื่อเบราว์เซอร์ไปแล้ว |

กฎ: body จบโดยไม่มี `done`/`error` = client ถือว่าล้ม (`StreamCutError`) ; type ที่ไม่รู้จัก = ข้าม (server เพิ่ม event ได้) ; frame เสีย = ล้ม (`StreamProtocolError`) ; ไม่ส่งข้อความ exception ไปให้ client เด็ดขาด มีแค่รหัสคงที่ `refused`, `truncated`, `loop_limit`, `bad_answer`, `model_error`, `not_configured`, `internal`

ก่อนเริ่ม stream ตอบเป็น Problem Details เหมือน Go API: 400, 401, 403, 404, 405, 411, 413, 415, 503

## 6. Stream ใน tool loop

ดู `assistant.py`: `stream_turn`

```python
with messages.stream(**request) as stream:
    for event in stream:
        forward(event, emit)
    return stream.get_final_message()
```

- `get_final_message()` คืนก้อนเดียวกับ `create` เดิม loop (`tool_round`, `final_text`, `log_usage`) จึงไม่ต้องรู้ว่า stream
- `forward` แปลง event ของ SDK เป็น event ของเรา มี `text` กับ `content_block_start` ชนิด `fallback`
- `answer(..., emit)` รับ sink ใหม่ ค่าเริ่มต้น `ignore_event` ดังนั้น `ask.py` และ test บทที่ 16 ทำงานเหมือนเดิม
- `tool_round` ส่ง event `tool` ตามผลของ `run_tool` การค้นล้มจึงเป็นแค่ข้อความสีเหลืองในหน้า ไม่ใช่หน้าพัง

## 7. Fallback และ `reset`

เมื่อเปิด `fallbacks` model แรกอาจเขียนไปแล้วครึ่งหนึ่งก่อนถูกปฏิเสธ แล้ว model อื่นเริ่มใหม่ ข้อความครึ่งแรกไม่ใช่คำตอบ

- สด: `forward` ส่ง `reset` เมื่อเจอ block `fallback` หน้าเว็บล้างคำตอบ
- `reset` ถูกส่งหลังจบแต่ละ tool round ด้วย (ใน `assistant.py`) เพราะข้อความก่อนเรียก tool ไม่ใช่คำตอบสุดท้าย
- หลังจบ: `answer_blocks` ตัดทุกอย่างก่อน block `fallback` สุดท้าย `final_text` จึงไม่รวมข้อความของ model ที่ถอย (นี่แก้พฤติกรรมของโค้ดบทที่ 16 ด้วย)
- ถ้าจบด้วย `refused` หน้าเว็บล้างคำตอบเหมือนกัน

หมายเหตุ: บทที่ 16 อ้าง `messages.create` ใน loop ตอนนี้เป็น `messages.stream` บทนั้นไม่ได้แก้

## 8. ยกเลิก

ผู้ใช้ปิดแท็บ → เขียนลง socket ล้ม (`OSError`) → `make_sink` โยน `ClientGone` → ออกจาก `with` → SDK ปิด connection ไป Anthropic → หยุดเสียเงิน (`test_client_gone_stops_everything`, `test_closed_browser_closes_the_model_stream`)

ข้อจำกัด: server รู้ว่าเบราว์เซอร์ไปแล้ว **เฉพาะตอนเขียน** ระหว่าง model คิดเงียบ ๆ ไม่มี event ให้เขียน จึงส่ง `ping` ทุก thinking/block start เพื่อให้รู้เร็วขึ้น แต่ไม่ครบ เพดานคือ `max_tokens` × `MAX_MODEL_CALLS`

## 9. ความปลอดภัย: endpoint ที่เสียเงิน

| ชั้น | กันอะไร |
|---|---|
| bind `127.0.0.1` เท่านั้น (`load_agent_addr` ปฏิเสธ `0.0.0.0`) | คนอื่นในเครือข่ายใช้ key เรา |
| ตรวจ `Host` เป็น `localhost`/`127.0.0.1` | DNS rebinding: เว็บร้ายชี้ชื่อตัวเองมาที่ 127.0.0.1 เบราว์เซอร์มองว่า same-origin แต่ `Host` ยังเป็นชื่อร้าย |
| `Sec-Fetch-Site` / `Origin` เทียบ `Host` | CSRF แบบเดียวกับ `http.CrossOriginProtection` ของ Go |
| ต้องเป็น `application/json` | ฟอร์มข้ามเว็บส่งชนิดนี้ไม่ได้โดยไม่ผ่าน preflight ซึ่ง server ไม่ตอบ |
| ต้อง login: ส่ง cookie ไป `GET /me` ของ Go | ไม่ให้ใครก็ได้เรียก |
| ใช้ `httpx2.Client` แยกสำหรับตรวจ session | client เก็บ `Set-Cookie` ไว้ ถ้าใช้ร่วมกับ tools cookie ของคนหนึ่งอาจติดไปกับอีกคน (`test_streams_an_answer`) |
| body ≤ 4096 ไบต์, ข้อความ 1–500 ตัวอักษร, `extra="forbid"` | ใช้เงินกับ input ใหญ่ |
| ตอบพร้อมกันได้ 2 คำถาม ที่เกินได้ 503 และผู้ใช้เดียวถามได้ทีละคำถาม ที่เกินได้ 429 (Exercise) | ค่าใช้จ่ายพุ่ง |
| socket timeout 15 วินาที | client ที่ค้างยึด thread |
| log แค่ `chat outcome=…` | คำถาม คำตอบ cookie ห้ามลง log (`test_streams_an_answer` ใช้ canary) |
| แสดงคำตอบเป็น text (`whitespace-pre-wrap`) | model เขียน `<img onerror=…>` ก็ไม่เป็น HTML (`markup in the answer is shown as text`) |

กับดักที่พบตอน review: `http.cookies.SimpleCookie` เจอ cookie เสียตัวหนึ่ง (แอปอื่นบน localhost ตั้งได้) แล้ว **ทิ้งทุก cookie ที่ตามหลัง** ผู้ใช้ที่ login แล้วจะได้ 401 `session_token` จึงแยก `;` เอง (`test_other_cookies_do_not_hide_the_session`)

## 10. Retry: ทำเท่าที่พอ

- SDK retry เอง (408, 409, 429, 5xx, connection error) **เฉพาะก่อน stream เริ่ม** ตั้งชัดใน `make_anthropic_client`: `max_retries=2`, timeout อ่าน 60 วินาที, connect 5 วินาที
- error กลางทาง **ไม่ retry**: ข้อความที่ส่งไปแล้วจะซ้ำ และจ่ายเงินสองรอบ
- ปุ่ม "ลองใหม่" ในหน้าเป็น request ใหม่ ถามคำถามเดิม และจ่ายเงินใหม่
- เลื่อนไปบทที่ 18: backoff เอง, rate limit ต่อผู้ใช้, provider adapter

error ระหว่างอ่าน stream (`httpx2.ReadTimeout`) SDK ไม่ห่อเป็น `AnthropicError` `error_code` จึงจับ `httpx2.HTTPError` เป็น `model_error` ด้วย ไม่งั้นจะถูกนับเป็น bug (`internal`)

## 11. ฝั่ง React

| ไฟล์ | หน้าที่ |
|---|---|
| `web/src/api/chat.ts` | `splitFrames`, `parseFrame`, `streamChat` |
| `web/src/chat/chatState.ts` | state และ reducer ล้วน ๆ ทดสอบโดยไม่ render |
| `web/src/chat/useChat.ts` | `send`, `stop`, `retry`, `AbortController` ใน `useRef` |
| `web/src/chat/ChatPage.tsx` | หน้า `/chat` |

จุดที่ต้องระวัง:

- `res.body.pipeThrough(new TextDecoderStream())`: ตัวอักษรไทย 3 ไบต์อาจถูกตัดกลางระหว่างสอง chunk ถอดทีละ chunk จะได้ตัวเสีย (`a Thai character split…`)
- chunk ไม่ตรงกับเฟรม: `splitFrames` เก็บส่วนที่ยังไม่จบไว้ใน `buffer`
- `AbortController` ไม่ใช่ state เพราะการเปลี่ยนมันไม่ควร render ใหม่; cleanup ของ `useEffect` เรียก `abort()` ตอนออกจากหน้า
- `unlessAborted` (จากบทที่ 9) กัน event ที่มาสายไปทับ state ใหม่
- `<output aria-busy>`: ให้ screen reader รอจนคำตอบครบ (ยังไม่ได้ทดสอบกับ screen reader)

## 12. "Tool error ไม่ทำให้แอปพัง" สามชั้น

1. `run_tool` จับ `ToolError` → `tool_result` ที่ `is_error` model ตอบต่อได้ (บทที่ 16)
2. `run_and_report` ส่ง event `tool` ที่ `ok:false` หน้าเว็บแสดงบรรทัดสีเหลือง คำตอบยังมาต่อ (`test_tool_outcome_is_reported`, `a failed tool shows a note`)
3. ความล้มเหลวอื่นกลายเป็น event `error` พร้อมรหัส หน้าเว็บเก็บคำตอบครึ่งเดียวไว้และมีปุ่มลองใหม่ ไม่ใช่หน้าขาว

## 13. Common Mistakes

- ถอด UTF-8 ทีละ chunk (ตัวอักษรไทยแตก)
- คิดว่า `EventSource` ใช้กับ POST ได้
- เชื่อ `Origin` อย่างเดียวโดยไม่ตรวจ `Host`
- ใช้ HTTP client เดียวกันตรวจ session และเรียก tool
- ไม่ปิด stream เมื่อ client ไป (จ่ายเงินให้คำตอบที่ไม่มีใครอ่าน)
- ส่งข้อความของ exception ไปให้เบราว์เซอร์ (อาจยกคำถามของผู้ใช้กลับมา)
- render คำตอบด้วย `dangerouslySetInnerHTML`

## 14. ข้อจำกัดที่ยังเหลือ

- แต่ละ request ถามคำถามเดียว ไม่มีความจำ ไม่มี markdown
- ไม่ตรวจว่าเบราว์เซอร์ไปแล้วขณะ model คิดเงียบ ๆ และไม่มี deadline รวมต่อ request
- `http.server` ของ stdlib ไม่ได้ทำมาให้ใช้บนอินเทอร์เน็ต ที่ปลอดภัยพอเพราะ bind loopback เท่านั้น ทางเลื่อนระดับคือ Starlette + uvicorn
- ผู้ใช้หนึ่งคนถามได้ทีละคำถาม (Exercise) แต่ยังไม่มี rate limit ต่อเวลา: ถามจบแล้วถามใหม่ได้ทันที
- ยังไม่กรอง control/bidi character ในคำตอบ ไม่ได้ตรวจ screen reader
- `scripts/dev.sh` ยังไม่เปิด agent ให้ (รันเองตามหัวข้อ 3)

## 15. Exercise: หนึ่งผู้ใช้ถามได้ทีละคำถาม

ตอนนี้ผู้ใช้คนเดียวกันเปิดสองแท็บแล้วกินทั้งสอง slot ได้ ให้จำกัด **ต่อผู้ใช้** เหลือหนึ่งคำถามที่กำลังตอบ

เกณฑ์ผ่าน:

- คำขอที่สองจากผู้ใช้เดียวกันขณะที่แรกยัง stream อยู่ได้ **429** (Problem Details) ผู้ใช้อื่นไม่โดน
- ปล่อย slot เสมอ ทั้งตอนสำเร็จ, error และตอนเบราว์เซอร์หลุด
- หน้าเว็บแสดงข้อความภาษาไทยและอังกฤษสำหรับ 429
- test: สองคำขอพร้อมกัน + ตรวจว่า slot คืนหลัง error
- ระวัง: ตรวจแล้วค่อยเพิ่มต้องเป็นขั้นเดียว (race)

**เฉลย** (Claude ใส่ตามคำขอผู้เรียน): ใน `server.py`

- `ChatServer.claim(user_id)` / `release(user_id)`: `Lock` ครอบการ "ตรวจว่ามีอยู่ใน `active_users` → ขอ slot → เพิ่ม" เป็นขั้นเดียว ถ้าแยกเป็นสองขั้น คำขอสองอันที่มาพร้อมกันผ่านการตรวจทั้งคู่
- ลำดับตรวจ: 429 (ผู้ใช้นี้ยุ่งอยู่) ก่อน 503 (slot เต็ม) ผู้ใช้ที่ยุ่งอยู่จึงไม่ได้ slot ไปโดยไม่จำเป็น
- `admit` คืน `user_id` ด้วย `do_POST` เรียก `claim` ก่อน `run_chat`; `run_chat` เรียก `release` ใน `finally` จึงคืนทุกกรณี: สำเร็จ, error, `ClientGone`
- ฝั่งเว็บ: 429 → `chatOneAtATime` (ไทย/อังกฤษ) ใน `chatText.ts`
- test: `test_one_question_at_a_time_per_user`, `test_the_limit_is_per_shopper`, `test_the_claim_is_freed_after_a_failure`, และเคส 429 ใน `Chat.test.tsx` ข้อจำกัด: test เหล่านี้ส่งคำขอที่สองหลังคำขอแรกเริ่มแล้ว ไม่ได้ยิงพร้อมกันจริง จึงไม่พิสูจน์ว่า `Lock` กัน race ได้ (ผู้เขียนไม่ได้ลองถอด `Lock` เพื่อดูว่า test ล้มหรือไม่)

ข้อสังเกต: กด Stop แล้วถามใหม่ทันที อาจโดน 429 เพราะ server ยังไม่รู้ว่า connection เก่าหลุด จนกว่าจะเขียนครั้งถัดไป

## 16. Knowledge Check

1. ทำไมไม่ใช้ `EventSource`
2. เมื่อปิดแท็บ อะไรทำให้การเรียก Anthropic หยุด
3. cookie เป็น `SameSite=Lax` อยู่แล้ว ทำไมยังตรวจ `Origin`/`Host`
4. ทำไมไม่ retry ตอน error กลาง stream
5. ทำไมแสดงคำตอบเป็น text ไม่ใช่ markdown หรือ HTML
6. `reset` ป้องกันอะไร
7. ทำไมใช้ `TextDecoderStream` ไม่ถอดรหัสทีละ chunk

### เฉลย

1. ส่งได้แค่ GET: ส่งคำถามใน body และ header เองไม่ได้
2. การเขียนล้ม → `ClientGone` → ออกจาก `with messages.stream(...)` → SDK ปิด connection ถ้า model กำลังคิดเงียบ ไม่มีการเขียน จะยังไม่รู้
3. `SameSite` ครอบคลุม *site* เดียวกัน (`localhost` ทุกพอร์ตเป็น site เดียว) แอปอื่นบนเครื่องจึงยังส่งได้ และ DNS rebinding ทำให้ดูเป็น same-origin; `Host` allow-list กับ `Sec-Fetch-Site` ปิดสองทางนี้
4. ข้อความที่ส่งไปแล้วจะซ้ำหรือขัดกัน และจ่ายเงินสองรอบ SDK เองก็ retry เฉพาะก่อนเริ่ม stream
5. ผู้เขียนคำตอบคือ model ซึ่งอ่านข้อมูลที่ผู้ใช้คนอื่นเขียน (ชื่อสินค้า) markup จึงเป็น input ที่ไม่น่าเชื่อถือ React escape text ให้เอง
6. คำตอบครึ่งเดียวของ model ที่ถอยผ่าน fallback จะไม่ติดอยู่กับคำตอบของ model ตัวถัดไป
7. UTF-8 ไทยใช้ 3 ไบต์ต่อตัว chunk อาจตัดกลางตัว ถอดทีละ chunk ได้อักขระเสีย `TextDecoderStream` เก็บไบต์ค้างไว้รอ chunk ถัดไป

## อ่านต่อ

Streaming Messages และ SSE ใน https://platform.claude.com/docs (ผู้เขียนอ่านจากซอร์สของ SDK 1.17.0 ที่ติดตั้ง ไม่ได้เปิดหน้าเว็บใน session นี้)
