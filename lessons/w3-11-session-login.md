---
id: w3-11-session-login
phase: backend
week: 3
title: "Login ด้วย Session Cookie: รหัสผ่าน, token และ CSRF"
tier: must
estimated_hours: 4
prerequisites: [w3-10-atomic-stock, w2-08-openapi-contract-test]
capstone_milestone: M2
outcome: "สมัคร, login, ดูตัวเอง และ logout ผ่าน API ได้ โดยไม่เก็บรหัสผ่านหรือ token ตรง ๆ"
tested_with: "Go 1.27.4 (windows) · Go 1.26 (docker, -race) · PostgreSQL 16 · x/crypto 0.55.0 · curl 8.7.1"
last_verified: 2026-12-08
---

# บทที่ 11 — Login ด้วย Session Cookie

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| `gofmt -l .`, `go vet ./...`, golangci-lint 2.15.0, `go test -count=1 ./...` | ✅ |
| migration 0002 บน `marketplace_test` | ✅ |
| `-race -count=3` ใน docker รวม integration test | ✅ |
| `curl` กับ server จริง (memory store): 201, 201, 200, 403, 204, 401 | ✅ |
| เฉลย Exercise | ✅ ทดสอบในสำเนานอก repo (test และ lint ผ่าน) **ไม่ได้ใส่ใน `api/`** |
| ลองจากเบราว์เซอร์ / ผ่าน Vite proxy | ⏭️ ยังไม่มีหน้า login |
| `curl` กับ PostgreSQL store | ⏭️ ไม่ได้รัน |

## 1. Learning Objectives

1. อธิบายว่า server จำได้อย่างไรว่าใคร login อยู่
2. เก็บรหัสผ่านด้วย argon2id
3. ตั้ง cookie ให้ปลอดภัย และรู้ว่าแต่ละ attribute กันอะไร
4. กัน CSRF
5. เขียน middleware ที่ใส่ user ลงใน `context`

## 2. Session cookie หรือ JWT

HTTP จำอะไรไม่ได้ ทุก request ต้องพกหลักฐานมาเอง

| | Session cookie (ที่เราใช้) | JWT |
|---|---|---|
| ข้อมูลอยู่ที่ | server (ตาราง `sessions`) | ในตัว token |
| logout | ลบแถว มีผลทันที | token ยังใช้ได้จนหมดอายุ |
| ต่อ request | query 1 ครั้ง | ตรวจลายเซ็น |

ใน Vue คุณอาจเคยเก็บ token ใน `localStorage` แล้วใส่ header `Authorization` ใน axios interceptor วิธีนั้น script ใดก็ตามบนหน้าอ่าน token ได้ ถ้าโดน XSS คือโดนขโมย cookie แบบ `HttpOnly` อ่านจาก JavaScript ไม่ได้ และเบราว์เซอร์ส่งให้เอง คุณไม่ต้องเขียน interceptor

## 3. เก็บรหัสผ่าน

ห้ามเก็บรหัสผ่านตรง ๆ และ **SHA-256 ก็ไม่พอ** เพราะเร็วเกินไป คนที่ได้ฐานข้อมูลไปจะเดาได้จำนวนมหาศาลต่อวินาที

argon2id ตั้งใจให้ช้าและกินหน่วยความจำ ผลลัพธ์เก็บเป็นข้อความเดียว:

```
$argon2id$v=19$m=19456,t=2,p=1$<salt>$<key>
```

- **salt** สุ่มใหม่ทุกครั้ง รหัสเดียวกันจึงได้ hash คนละค่า
- **m, t, p** เก็บไว้ในข้อความ วันหลังเพิ่มค่าได้โดย user เก่ายัง login ได้
- เทียบด้วย `subtle.ConstantTimeCompare` ไม่ใช้ `==`

โค้ด: [password.go](../api/internal/auth/password.go)

**อย่าบอกใบ้ว่าอีเมลมีจริงไหม:** อีเมลไม่มีกับรหัสผิดได้ 401 ข้อความเดียวกัน และเมื่ออีเมลไม่มี เรายัง verify กับ `dummyHash` เพื่อให้ใช้เวลาใกล้เคียงกัน

## 4. Session token

```go
b := make([]byte, 32)          // 256 บิตจาก crypto/rand
if _, err := rand.Read(b); err != nil {
    return "", err
}
```

ฐานข้อมูลเก็บแค่ `sha256(token)` ถ้า backup หลุด คนอ่านเอาไป login ไม่ได้

ทำไมที่นี่ใช้ hash เร็วได้ แต่รหัสผ่านไม่ได้: คนตั้งรหัสจากสิ่งที่จำได้จึงเดาได้ ส่วนเลขสุ่ม 256 บิตเดาไม่ได้

## 5. Cookie

```
Set-Cookie: __Host-session=...; Path=/; Max-Age=604800; HttpOnly; Secure; SameSite=Lax
```

| attribute | กันอะไร |
|---|---|
| `HttpOnly` | JavaScript อ่านไม่ได้ (XSS ขโมย token ไม่ได้ แต่ยังส่ง request แทนได้) |
| `Secure` | ไม่ส่งผ่าน HTTP ธรรมดา (Chrome/Firefox ยกเว้นให้ `localhost` แต่ยังไม่ได้ลองในเบราว์เซอร์) |
| `SameSite=Lax` | ไม่ส่งไปกับ POST ที่มาจากเว็บอื่น |
| `__Host-` | เบราว์เซอร์ยอมรับต่อเมื่อมี `Secure`, `Path=/`, ไม่มี `Domain` ทำให้ subdomain อื่นวาง cookie ทับไม่ได้ |

**จุดที่พลาดบ่อย:** logout ต้องส่ง cookie ที่ชื่อและ `Path` ตรงกับตอน login ไม่งั้นเบราว์เซอร์ไม่ลบ โค้ดจึงใช้ `newSessionCookie` ตัวเดียวทั้งสองทาง

## 6. CSRF

เว็บร้ายใส่ฟอร์มที่ยิง POST มาหาเรา เบราว์เซอร์อาจแนบ cookie ไปให้ `SameSite=Lax` ช่วยได้มาก แต่ subdomain ของเราเองยังนับเป็น "same site"

Go 1.25 มี `http.CrossOriginProtection`:

1. `GET`, `HEAD`, `OPTIONS` ปล่อยผ่าน (ห้ามใช้ GET เปลี่ยนข้อมูล)
2. ดู header `Sec-Fetch-Site` ที่เบราว์เซอร์ใส่เอง ถ้าไม่ใช่ `same-origin` หรือ `none` ปฏิเสธ
3. เบราว์เซอร์เก่าที่ไม่มี header นี้ จะเทียบ `Origin` กับ `Host`
4. ไม่มีทั้งคู่ (curl, agent) ปล่อยผ่าน เพราะไม่ใช่เบราว์เซอร์ที่ถูกหลอกให้แนบ cookie

ไม่ต้องมี CSRF token และ frontend ไม่ต้องแก้อะไร

## 7. เดินดูโค้ด

| ลำดับ | ไฟล์ | ดูอะไร |
|---|---|---|
| 1 | [service.go](../api/internal/auth/service.go) | `Register`, `Login`, `Authenticate`, `Logout` ไม่รู้จัก HTTP |
| 2 | [repository.go](../api/internal/auth/repository.go) | interface; `UserBySession` รับ `now` เพื่อให้ test เลื่อนเวลาได้ |
| 3 | [authtest.go](../api/internal/auth/authtest/authtest.go) | contract test ที่ memory และ postgres ต้องผ่านเหมือนกัน |
| 4 | [0002 migration](../api/migrations/0002_create_users_and_sessions.sql) | `UNIQUE (email)` ตัดสินเมื่อสองคนสมัครพร้อมกัน |
| 5 | [postgres/auth.go](../api/internal/postgres/auth.go) | แปลง SQLSTATE `23505` เป็น `ErrEmailTaken` |
| 6 | [httpapi/auth.go](../api/internal/httpapi/auth.go) | cookie, handler, `requireUser`, CSRF |

`requireUser` เทียบได้กับ navigation guard ของ Vue Router แต่ **ต่างกันเรื่องสำคัญ:** guard ฝั่ง frontend เป็นแค่ความสะดวก ใครก็ข้ามได้ การตรวจจริงต้องอยู่ที่ server

กับดักใน Go: key ของ `context` ต้องมี type ของตัวเอง

```go
type userCtxKey struct{}
```

ถ้าใช้ `ctxKey{}` ตัวเดิม ค่าจะเท่ากับ `requestIDKey` (struct ว่าง type เดียวกันเท่ากันเสมอ) แล้วทับกัน

## 8. ลองเอง

ถ้าใช้ PostgreSQL ต้อง migrate ก่อน (`scripts/migrate.sh` ด้วย `DB_PORT` 5433 บนเครื่องนี้) ถ้าใช้ memory store รันได้เลย แต่ user หายเมื่อปิด

```bash
cd api && go run ./cmd/api
```

อีก terminal (Git Bash):

```bash
U='{"email":"somchai@example.com","password":"correct horse battery staple"}'
curl -i -H 'Content-Type: application/json' -d "$U" http://localhost:8080/users
curl -i -c jar.txt -H 'Content-Type: application/json' -d "$U" http://localhost:8080/sessions
curl -i -b jar.txt http://localhost:8080/me
curl -i -b jar.txt -X DELETE -H 'Sec-Fetch-Site: cross-site' http://localhost:8080/sessions/current   # 403
curl -i -b jar.txt -c jar.txt -X DELETE http://localhost:8080/sessions/current                       # 204
curl -i -b jar.txt http://localhost:8080/me                                                          # 401
rm jar.txt
```

## 9. Contract test บังคับอะไร

เพิ่ม path ใน `openapi.yaml` แล้ว `assertSpecCovered` เรียกร้องให้มี test ครบทุก status จึงมี case ใหม่ 26 แถว รวม 500 และ 503 ของ endpoint ที่ใช้ฐานข้อมูล

แถว 500/503 ของ `/me` ต้องส่ง cookie อะไรก็ได้ ถ้าไม่ส่ง โค้ดตอบ 401 ก่อนแตะ repository

## 10. Common Mistakes

- เก็บ token ตรง ๆ ในฐานข้อมูล
- ข้อความ error ต่างกันระหว่างอีเมลไม่มีกับรหัสผิด
- log อีเมล, รหัสผ่าน หรือ token
- ลืม `HttpOnly` หรือ `Secure`
- ส่ง token กลับใน JSON ด้วย
- หลัง `go get` ไม่ดู diff ของ `go.mod` (บรรทัด `go` ขยับได้)

## 11. Security: สิ่งที่ยังขาด

**ยังห้ามเปิดออกอินเทอร์เน็ต**

- `POST /products` ยังไม่ต้อง login (Exercise)
- ไม่มี rate limit: เดารหัสได้ไม่จำกัด และ argon2 ใช้ 19 MiB ต่อครั้ง ยิง login พร้อมกันจำนวนมากทำให้หน่วยความจำหมดได้
- `POST /users` ตอบ 409 จึงรู้ได้ว่าอีเมลไหนสมัครแล้ว
- session หมดอายุแล้วยังค้างในตาราง
- ยังไม่มี "ออกจากทุกอุปกรณ์", การเปลี่ยนรหัส, การยืนยันอีเมล

## 12. Exercise — ต้อง login ก่อนสร้างสินค้า

**โจทย์:** ให้ `POST /products` ตอบ 401 เมื่อไม่ได้ login

1. เพิ่ม 401 ใน `openapi.yaml` ของ `createProduct` แล้วรัน test ดูว่ามันฟ้องอะไร
2. ใช้ `requireUser` ที่มีอยู่
3. แก้ test เดิมให้ login ก่อน

**คำใบ้:** test `TestCreateProductCannotOverwriteExisting` ยังผ่านแม้ไม่ได้ login เพราะอะไร และมันยังทดสอบสิ่งที่ตั้งใจอยู่ไหม

<details><summary>เฉลย</summary>

[handler.go](../api/internal/httpapi/handler.go):

```go
mux.HandleFunc("POST /products", h.requireUser(h.createProduct))
```

`openapi.yaml` ใน `createProduct`:

```yaml
      security:
        - cookieAuth: []
      # และใน responses
        "401": { $ref: "#/components/responses/Problem" }
```

helper ใน `auth_test.go`:

```go
// withCookie returns h as seen by a client that always sends c.
func withCookie(h http.Handler, c *http.Cookie) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(c)
		h.ServeHTTP(w, r)
	})
}

// loggedIn returns h with the test user registered and logged in.
func loggedIn(t *testing.T, h http.Handler) http.Handler {
	t.Helper()
	return withCookie(h, loginCookie(t, h))
}
```

ใน `create_test.go` ทุก test และ `TestCreateProductPriceUpperBound` เพิ่มหลังสร้าง handler:

```go
h = loggedIn(t, h)
```

ใน `contract_test.go`:

```go
creator := withCookie(ok, cookie)
downCreator, hangCreator := loggedIn(t, down), loggedIn(t, hang)
```

แล้วให้แถว create (201, 400, 413, 415, 422) ใช้ `creator`, แถว 500 ใช้ `downCreator`, แถว 503 ใช้ `hangCreator` และเพิ่ม:

```go
contractCase{name: "create without login", handler: ok, method: "POST", target: "/products", contentType: jsonType, body: valid, want: 401},
```

คำตอบของคำใบ้: ถ้าไม่ login คำขอโดน 401 ก่อน สินค้า `p1` จึงไม่ถูกแตะ test ผ่านแบบไม่ได้ทดสอบอะไร
</details>

หลังทำ Exercise แล้ว ทุกคนที่สมัครได้ก็ยังสร้างสินค้าได้ การแยกสิทธิ์ (authorization) เป็นเรื่องถัดไป

## 13. Knowledge Check

**1. ฐานข้อมูลหลุด คนร้ายเอา `token_hash` ไปใส่ cookie ได้ไหม**
<details><summary>เฉลย</summary>ไม่ได้ server จะ hash ซ้ำอีกรอบ ค่าจึงไม่ตรง</details>

**2. `HttpOnly` กัน XSS ได้หมดไหม**
<details><summary>เฉลย</summary>ไม่ script อ่าน cookie ไม่ได้ แต่ยังยิง request จากหน้าเราได้ โดยเบราว์เซอร์แนบ cookie ให้</details>

**3. ทำไม login ไม่ตอบ 422 เมื่อรหัสสั้น**
<details><summary>เฉลย</summary>login ไม่ตรวจกฎการตั้งรหัส ผิดคือ 401 เหมือนกันหมด ไม่บอกใบ้</details>

## 14. References

ค่า argon2id (OWASP Password Storage Cheat Sheet), ความยาวรหัส 15 ตัว (NIST SP 800-63B-4), พฤติกรรม `CrossOriginProtection` และกฎ `__Host-` มาจากความรู้ของผมและผล test **ไม่ได้เปิดอ่านเอกสารใน session นี้**

- https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html
- https://pages.nist.gov/800-63-4/sp800-63b.html
- https://pkg.go.dev/net/http#CrossOriginProtection

RFC 9110 ระบุว่า 401 ควรมี `WWW-Authenticate` แต่ cookie ไม่มี scheme ที่ลงทะเบียนไว้ เราจึงไม่ส่ง
