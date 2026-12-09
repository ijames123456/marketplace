---
id: w4-18-retry-ratelimit-adapter
phase: llm
week: 4
title: "Retry, Rate Limit และ Provider Adapter"
tier: must
estimated_hours: 2
prerequisites: [w4-17-streaming-chat, w4-16-tool-calling]
capstone_milestone: M4
outcome: "model ล้มชั่วคราวแล้วลองใหม่เอง (backoff + jitter + Retry-After); ผู้ใช้ถามถี่เกินได้ 429 พร้อม Retry-After; ทุก provider ใช้ error และ retry ชุดเดียวกัน; test offline ผ่าน"
tested_with: "Python 3.12.1 (uv 0.7.14) · anthropic 1.17.0 · เรียก Claude API จริง: ไม่ได้ทดสอบ"
last_verified: 2026-12-09
---

# บทที่ 18 — Retry, Rate Limit และ Provider Adapter

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| agent: ruff format/check, pytest (274 ผ่าน, 1 skip) | ✅ |
| เรียก Claude / Gemini API จริง (header `Retry-After`, status 529 ที่ผู้ให้บริการส่งจริง) | ⏭️ ไม่ได้ทดสอบ |
| ตรวจว่า `stream().__enter__` ของ SDK 1.17.0 ส่ง request จริง | ✅ อ่านซอร์สที่ติดตั้ง (`BetaMessageStreamManager.__enter__`) |
| web: format:check, lint, vitest 125 กรณี, build (รวม tsc) | ✅ |
| ดูหน้า `/chat` ที่โดน 429 ในเบราว์เซอร์จริง, screen reader | ⏭️ ไม่ได้ทดสอบ (ทดสอบด้วย fake timers ใน jsdom เท่านั้น) |
| CI บน GitHub Actions | ⏭️ ยังไม่ได้ push |
| `api/` | ไม่มีการเปลี่ยน |

## 1. Learning Objectives

- แยก error ที่ "ลองใหม่แล้วอาจผ่าน" ออกจาก error ที่ลองกี่ครั้งก็ล้ม
- เขียน exponential backoff + full jitter, เคารพ `Retry-After`, และมี deadline
- รู้ว่าทำไมต้อง retry **ก่อน byte แรก** เท่านั้น
- เขียน token bucket ต่อผู้ใช้ที่ thread-safe และใช้หน่วยความจำจำกัด
- ทำให้ provider สลับกันได้จริง: contract เดียว, error ชุดเดียว

## 2. ปัญหา

ก่อนบทนี้:

- Anthropic retry ด้วย SDK (`max_retries=2`) แต่ Gemini และ Ollama **ไม่ retry เลย** ทั้งที่ free tier ตอบ 429 บ่อย
- `LLMError` เก็บแค่ข้อความ จึงรู้ไม่ได้ว่า status อะไรหรือ server ขอให้รอกี่วินาที
- **บั๊ก**: `LLMError` สืบทอด `ExtractionError` และ `error_code` ใช้ "คลาสแรกที่ตรง" จึงตอบ `bad_answer` ("ตอบในรูปแบบที่ใช้ไม่ได้") แทน `model_error` เมื่อ Gemini ตอบ 429/503 แก้โดยวาง `LLMError` ไว้ก่อน `ExtractionError` (`test_error_codes`)
- ผู้ใช้ถามจบแล้วถามใหม่ได้ทันทีไม่จำกัด: คนเดียวใช้เงินหมดได้

## 3. error ไหน retry ได้

| status / error | retry? | เหตุผล |
|---|---|---|
| ไม่มีคำตอบ (network, timeout) | ได้ | ปัญหาชั่วคราว |
| 408, 409, 429, 5xx (529 overloaded ด้วย) | ได้ | server ขอ/น่าจะผ่านภายหลัง |
| 400, 401, 403, 404, 413, 422 | ไม่ | request หรือ key ผิด ส่งซ้ำก็ผิดเหมือนเดิม |
| `RefusedError`, `InvalidOutputError` | ไม่ | model ตอบแล้ว ส่งซ้ำเสียเงินเพิ่ม |

โค้ด: `retry.transient(error)` คืน `Transient(status, retry_after)` หรือ `None`

## 4. Exponential backoff + jitter

รอ `random(0, min(cap, base × 2^n))` วินาที (`base=1`, `cap=8`) ครั้งแรกรอไม่เกิน 1, สอง 2, สาม 4 …

ถ้าไม่สุ่ม ทุกคนที่ล้มพร้อมกัน (provider ล่ม 1 วินาที) จะ retry พร้อมกันอีก เกิด "thundering herd" การสุ่มทั้งช่วง 0..ceiling (full jitter) กระจายพวกเขาออก ฟังก์ชัน `backoff(attempt, policy, rand)` รับ `rand` เข้ามาเพื่อให้ test ใส่ตัวที่คืนค่าสูงสุดแล้วได้ตัวเลขที่ทำนายได้ (`[1, 2, 4, 8, 8]`)

## 5. Retry-After และ deadline

- ถ้า server ส่ง `Retry-After: 5` รออย่างน้อย 5 วินาที (`max(backoff, retry_after)`)
- รับเฉพาะ **เลขวินาที** (`parse_retry_after`) วันที่แบบ HTTP-date ต้องเชื่อนาฬิกา เราเลือกใช้ backoff ของเราแทน; `nan`, `inf`, ค่าลบ → ไม่เชื่อ
- `Retry-After` เกิน `MAX_RETRY_AFTER` (20 วินาที) → **เลิก** ไม่ใช่รอ: การนอนค้างตรึง thread และหนึ่งใน 2 slot ของ server
- `RETRY_DEADLINE` 20 วินาทีนับจากการเรียก model ครั้งแรกของ **คำถามนั้น** (รวมทุกรอบของ tool loop เพราะ `RetryingMessages` หนึ่งตัวต่อหนึ่งคำถาม; ถ้านับใหม่ทุกครั้งที่เรียก 4 รอบจะรอได้ ~80 วินาที): ถ้ารอรอบถัดไปแล้วจะเลยเส้นนี้ ไม่เริ่มรอ (`next_delay` คืน `None`)

## 6. Retry ก่อน byte แรกเท่านั้น

```
RetryingStream.__enter__  ──▶ ส่ง request (SDK ส่งตอนนี้)   ← retry ได้
for event in stream: ...  ──▶ อ่าน token                    ← ห้าม retry
```

ถ้าอ่านไปแล้วครึ่งคำตอบแล้ว connection หลุด การ retry จะส่งข้อความซ้ำให้ผู้ใช้และจ่ายเงินสองรอบ (เหตุผลเดียวกับบทที่ 17) `RetryingStream` จึงห่อเฉพาะ `__enter__` ส่วน `__iter__` และ `get_final_message` ส่งต่อตรง ๆ (`test_a_failure_while_reading_is_not_retried`)

`WholeReplyStream` ของ Gemini/Ollama ก็ส่ง request ใน `__enter__` เหมือนกัน จึงใช้ตัวห่อเดียวกันได้

**ทำไมปิด retry ของ SDK** (`max_retries=0`): ถ้าเปิดทั้งสองชั้น หนึ่งคำถามเรียก 3×3 = 9 ครั้ง และ Gemini ไม่เคยมี retry มาก่อน นโยบายเดียวใช้กับทุก provider (`providers.anthropic_client`)

## 7. ping ก่อนรอ

`on_retry` ถูกเรียกก่อน `sleep` ทุกครั้ง server ใส่ `ping_notice(emit)` ซึ่งเขียน `: ping` ไปที่เบราว์เซอร์ ถ้าเบราว์เซอร์ไปแล้ว การเขียนล้ม → `ClientGone` → หยุด ไม่ต้องจ่ายเงินให้ครั้งถัดไป (`test_a_gone_browser_stops_the_retries`)

## 8. Rate limit: token bucket

แต่ละผู้ใช้มี "ถัง" จุได้ `RATE_BURST=5` โทเคน เติม 1 โทเคนทุก 60 วินาที (`RATE_PER_SECOND=1/60`) หนึ่งคำถามใช้หนึ่งโทเคน

| วิธี | ข้อเสีย |
|---|---|
| fixed window ("N ต่อนาที", รีเซ็ตทุกนาที) | ตรงขอบนาที ผ่านได้ 2N ในช่วงสั้น ๆ |
| sliding window log | เก็บเวลาของทุกคำขอ: หน่วยความจำ O(N) ต่อผู้ใช้ |
| **token bucket** | เก็บ 2 ตัวเลขต่อผู้ใช้ (โทเคน, เวลาล่าสุด) ยอมให้ถามรัวช่วงสั้นได้ |

`TokenBucketLimiter.wait_time(user)` ดูเฉยๆ, `take(user)` ใช้โทเคน (ตรวจ+ใช้เป็นขั้นเดียวใต้ `Lock`) คืน 0 เมื่อสำเร็จ หรือจำนวนวินาทีที่ต้องรอเมื่อถูกปฏิเสธ (ไม่เสียโทเคน)

## 9. ลำดับการตรวจใน `ChatServer.claim`

```
1. ผู้ใช้นี้กำลังตอบอยู่     → 429 (ไม่มี Retry-After)
2. limiter.wait_time > 0    → 429 + Retry-After: <วินาทีปัดขึ้น>
3. ไม่มี slot ว่าง          → 503
4. ผ่านหมด → limiter.take แล้วค่อยบันทึกว่ากำลังตอบ
```

- ใช้โทเคน **ท้ายสุด**: คำขอที่ถูก 503 ไม่เสียโทเคน (`test_a_busy_refusal_spends_no_token`)
- ตรวจและใช้อยู่ใต้ `self.lock` ตัวเดียว และลำดับ lock คือ server lock → limiter lock เสมอ จึงไม่เกิด deadlock
- `Retry-After` ปัดขึ้นเป็นจำนวนเต็ม (header ไม่มีเศษ) ถ้าปัดลง ผู้ใช้ลองก่อนเวลาแล้วโดนอีก

## 10. หน่วยความจำของ state ต่อผู้ใช้

`OrderedDict` + ตัดผู้ใช้ที่ใช้ล่าสุดนานสุดเมื่อเกิน `RATE_MAX_USERS` (10,000) ผู้ใช้ที่ไม่มีใน dict ถือว่ามีถังเต็ม ดังนั้นการลืมผู้ใช้ที่ถังเต็มอยู่แล้วไม่เสียอะไร **แต่การลืมผู้ใช้ที่ถังพร่องอยู่จะคืนถังเต็มให้เขา** (`test_memory_is_bounded_and_the_oldest_is_forgotten`) ที่ 10,000 คนบน loopback ยอมรับได้; ถ้าเปิดสู่ภายนอก ต้องใช้ที่เก็บภายนอก (Redis) และ restart server ก็รีเซ็ตทุกถัง

## 11. Provider Adapter: contract เดียว

เงื่อนไขที่ provider ต้องทำตามเพื่อ "สลับกันได้":

1. มี `beta.messages.create(**kw)` และ `.stream(**kw)` ที่ `__enter__` เป็นตัวส่ง request
2. ล้มด้วย `LLMError(status, retry_after)` หรือ error ของ SDK ที่ `transient()` รู้จัก
3. ข้อความ error ไม่มี request หรือ body (log ได้ปลอดภัย)

มีโรงงานเดียวต่อ provider ใน `providers.py`: `anthropic_client()`, `ollama_client`, `gemini_client`; `make_client(env)` เลือก, `make_retrying_client(env)` ห่อ retry ให้ CLI (`ask`, `cli`) ส่วน server ห่อเองต่อ request เพื่อใส่ ping

## 12. ทดสอบด้วยนาฬิกาปลอม

`FakeClock` (เวลาเดินเมื่อ `sleep` ถูกเรียก), `FlakyMessages` (ล้มตามสคริปต์แล้วค่อยตอบ) → test ไม่รอจริงและทำนายได้ ทั้งชุดรัน ~8 วินาที `test_threads_cannot_overspend` ยิง 20 thread แย่ง 5 โทเคนได้ 5 พอดี แต่พิสูจน์ได้แค่ว่า "ผ่านในรอบนี้" ไม่ใช่ว่าไม่มี race

## 13. Common Mistakes

- retry 4xx ทุกตัว (เสียเงิน/โดน ban)
- ใช้ backoff ไม่สุ่ม
- retry กลาง stream
- เปิดทั้ง retry ของ SDK และของเรา
- เชื่อ `Retry-After` ทุกค่า (60 วินาทีก็นอนรอ)
- ตรวจ limit และใช้โทเคนคนละ lock
- เก็บ state ต่อผู้ใช้โดยไม่จำกัดจำนวน
- ใส่ข้อความ exception ใน log ของ retry

## 14. ข้อจำกัดที่ยังเหลือ

- ไม่ยืนยัน header จริงของ Anthropic/Gemini (ไม่มี key): `retry-after-ms`, `x-should-retry` ยังไม่ได้ใช้
- limiter อยู่ใน process เดียว: หลาย instance ต่างคนต่างนับ
- การรอ retry ถือ slot นานสุด ~20 วินาที
- ยังไม่มี deadline รวมต่อ request ตอน stream (ต้องใช้ async cancel)
- นับถอยหลังในหน้าเว็บเริ่มจากเวลาที่ได้รับ header ไม่ใช่เวลาที่ server ปฏิเสธ จึงช้ากว่าจริงเท่าความหน่วงของ network (เล็กน้อย)
## 15. Exercise: แสดงเวลารอจาก `Retry-After` ในหน้า `/chat`

เกณฑ์ผ่าน:

- `ApiError` มีฟิลด์ `retryAfter` (วินาที) อ่านจาก header; ไม่มีหรือไม่ใช่เลข = `null`
- 429 ที่มี header แสดง "ลองใหม่ได้ในอีก N วินาที" (ไทย/อังกฤษ) และนับถอยหลัง
- ปุ่ม "ถาม" ปิดจนกว่าจะหมดเวลา
- 429 แบบ "ตอบคำถามก่อนหน้าอยู่" (ไม่มี header) ข้อความเดิม
- test ด้วย fake timers

**เฉลย** (Claude ใส่ตามคำขอผู้เรียน) ใน `web/`:

- `api/client.ts`: `ApiError.retryAfter` และ `parseRetryAfter` รับเฉพาะเลขจำนวนเต็ม (`/^\d{1,6}$/`) ค่าอื่นรวมวันที่ = `null`
- `chat/useCountdown.ts`: นับจาก deadline (`Date.now() + วินาที`) ไม่ใช่ "ลบทีละหนึ่ง" เพราะแท็บเบื้องหลังหน่วง timer; `restartKey` ทำให้ 429 ครั้งใหม่เริ่มนับใหม่แม้เลขเท่าเดิม
- `chat/chatText.ts`: `rateLimitMessage` เลือกระหว่างข้อความรอ, "ถามใหม่ได้แล้ว" และข้อความเดิม (ไม่มี header)
- `chat/ChatPage.tsx`: `ChatView` คำนวณ `waitSeconds` แล้วปิดปุ่ม "ถาม" และ "ลองใหม่" จนเป็น 0
- test: `tests/chat/rateLimit.test.tsx` (นับถอยหลังด้วย fake timers เฉพาะ `setInterval`/`Date` เพราะ `waitFor` ของ testing-library ต้องใช้ `setTimeout` จริง, header ใช้ไม่ได้ 5 แบบ, `parseRetryAfter`)

## 16. Knowledge Check

1. ทำไมต้อง jitter
2. ทำไมไม่ retry 400 หรือ 401
3. ทำไมเปิด retry ของ SDK กับของเราพร้อมกันไม่ได้
4. ทำไมคำขอที่ได้ 503 ไม่เสียโทเคน
5. ทำไมการลืมผู้ใช้ที่ถังเต็มไม่เสียอะไร และกรณีไหนที่เสีย
6. ทำไม ping ก่อนรอ
7. อะไรทำให้ provider "สลับกันได้"
8. ทำไมรับ `Retry-After` เฉพาะเลขวินาที

### เฉลย

1. ผู้ใช้ที่ล้มพร้อมกันจะ retry พร้อมกันอีก ทำให้ provider ล้มซ้ำ สุ่มกระจายเวลา
2. request หรือ key ผิด ส่งซ้ำก็ผิดเหมือนเดิมและเปลืองโควตา
3. จำนวนครั้งคูณกัน (3×3) และ Gemini/Ollama ไม่มี retry ของ SDK นโยบายต้องเป็นชุดเดียว
4. โทเคนถูกใช้หลังผ่านการตรวจ slot แล้ว คำขอที่ถูกปฏิเสธเพราะ server เต็มไม่ใช่ความผิดผู้ใช้
5. ผู้ใช้ที่ไม่มีใน dict ถือว่าถังเต็ม จึงเหมือนกันทุกประการ; เสียเมื่อลืมผู้ใช้ที่ถังพร่อง เขาได้ถังเต็มกลับคืน
6. เขียนล้มเมื่อเบราว์เซอร์ไปแล้ว → หยุดก่อนจ่ายเงินให้รอบถัดไป
7. contract เดียว: `create`/`stream` (ส่งใน `__enter__`) และ error ที่มี status/retry_after ไม่มีข้อความลับ
8. วันที่ต้องเชื่อนาฬิกาที่เราไม่ควบคุม ค่าผิดทำให้รอนานเกินหรือลองก่อนเวลา

## อ่านต่อ

RFC 9110 หัวข้อ `Retry-After` และบทความ "Exponential Backoff and Jitter" ของ AWS Architecture Blog (ผู้เขียนไม่ได้เปิดหน้าเว็บใน session นี้)
