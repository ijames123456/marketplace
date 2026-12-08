---
id: w3-12-react-login
phase: frontend
week: 3
title: "หน้า Login ใน React: Context, ฟอร์ม และ error ทุกสถานะ"
tier: must
estimated_hours: 3.5
prerequisites: [w3-11-session-login, w2-09-react-router-product-detail]
capstone_milestone: M2
outcome: "สมัคร, login, logout จากเว็บได้ และเห็นผู้ใช้จาก GET /me โดย JavaScript ไม่เคยแตะ token"
tested_with: "React 19.3 · React Router 8.5 · Vite 8.4 · Vitest 5.1.2 · Go 1.27.4 (windows) · Chrome 158 · Edge 158"
last_verified: 2026-12-08
---

# บทที่ 12 — หน้า Login ใน React

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| `npm run lint`, `npm test` (61 กรณี รวม test ของ Exercise), `npm run build` | ✅ |
| `curl` ผ่าน Vite proxy: header CSRF และ `Set-Cookie` | ✅ |
| Chrome 158 และ Edge 158 (headless, สคริปต์ Playwright, memory store) | ✅ |
| เฉลย Exercise | ✅ ใส่ใน `web/` ตามคำขอผู้เรียน |
| Firefox | ⏭️ ไม่ได้ติดตั้งในเครื่อง |
| Safari | ⏭️ ตรวจไม่ได้ (ไม่มี macOS/iOS) |
| เบราว์เซอร์กับ PostgreSQL store, screen reader, ใช้คีย์บอร์ดอย่างเป็นระบบ | ⏭️ ไม่ได้ตรวจ |

## 1. Learning Objectives

1. แชร์ "ใคร login อยู่" ให้ทุก component ด้วย Context
2. เขียนฟอร์มที่มีสถานะ pending และ error ครบ
3. แปลง HTTP status เป็นข้อความที่ผู้ใช้เข้าใจ
4. อธิบายว่าทำไม login ได้โดย JavaScript ไม่เคยเห็น token

## 2. รันก่อน

```bash
cd api && go run ./cmd/api          # memory store ไม่ต้องมีฐานข้อมูล
cd web && npm ci && npm run dev     # อีก terminal หนึ่ง
```

หรือ `scripts/dev.sh` (ใช้ PostgreSQL พอร์ต 5433 และรัน migration ให้) แล้วเปิด http://localhost:5173/register

## 3. เทียบ Vue

| Vue | React (บทนี้) | ไฟล์ |
|---|---|---|
| `provide`/`inject` หรือ Pinia | `createContext` / `useContext` | `auth/AuthProvider.tsx` |
| `v-model` | controlled input: `value` + `onChange` | `auth/AuthPages.tsx` |
| `@submit.prevent` | `onSubmit` + `event.preventDefault()` | `auth/AuthPages.tsx` |
| `router.push` | `useNavigate()` | `RegisterPage` |
| navigation guard | render `<Navigate>` | `LoginPage` |
| `useId` (3.5) | `useId` | `TextField` |

## 4. Token อยู่ที่ไหน

อยู่ใน cookie `__Host-session` เท่านั้น API เป็นคนตั้ง:

```
Set-Cookie: __Host-session=…; Path=/; Max-Age=604800; HttpOnly; Secure; SameSite=Lax
```

- `HttpOnly`: `document.cookie` อ่านไม่ได้ ถ้ามี XSS สคริปต์ขโมย token ไปใช้ที่อื่นไม่ได้
- `localStorage` อ่านได้จากทุกสคริปต์ในหน้า จึง**ห้ามเก็บ token ไว้ที่นั่น**
- `fetch` ส่ง cookie ไป origin เดียวกันเอง ไม่ต้องตั้ง `credentials` (ต่างจาก `withCredentials` ของ axios ที่ใช้ตอนข้าม origin)

JavaScript รู้แค่ `{id, email}` จาก `GET /me` และเก็บใน memory เมื่อ reload ก็ถาม server ใหม่

> HttpOnly ไม่ได้กัน XSS ทั้งหมด สคริปต์ร้ายยังส่ง request ในชื่อผู้ใช้ได้ขณะที่หน้าเปิดอยู่

## 5. State

```ts
type AuthState =
  | { status: "loading" }
  | { status: "anonymous" }
  | { status: "user"; user: User }
  | { status: "error" };
```

- ค่าเดียวแบบ union ทำให้ "มี user และมี error พร้อมกัน" เกิดไม่ได้
- ไม่ใช้ชื่อ `Session` เพราะใน CONTEXT.md คำนี้คือ record ของ login ฝั่ง server
- `GET /me` ตอบ 401 แปลว่า `anonymous` **ไม่ใช่ error** เหมือน 404 ของสินค้าในบทที่ 9
- หลัง `POST /sessions` ได้ 201 เราเรียก `GET /me` อีกครั้ง เพื่อพิสูจน์ว่าเบราว์เซอร์เก็บ cookie จริง
  - ได้ 401: เตือนว่า cookie ไม่ถูกเก็บ
  - `/me` ล้ม (503, เน็ตหลุด): ไม่ใช่ login ล้ม จึงขึ้นปุ่ม "ลองใหม่" ที่ header และบอกในฟอร์มว่ายังไม่ต้องส่งซ้ำ
- Logout ล้มเหลว **ยังแสดงว่า login อยู่** เพราะ cookie ยังใช้ได้ การแสดงว่าออกแล้วบนเครื่องที่ใช้ร่วมกันเป็นอันตราย

## 6. Error ของแต่ละ endpoint

| กรณี | สิ่งที่ผู้ใช้เห็น |
|---|---|
| login 401 | "อีเมลหรือรหัสผ่านไม่ถูกต้อง" ข้อความเดียว ไม่บอกว่าผิดตัวไหน |
| register 409 | ข้อความใต้ช่องอีเมล |
| register 422 | ข้อความใต้ช่องตาม `errors[].field` |
| 403 | คำขอถูกปฏิเสธเพราะไม่ได้มาจากหน้าเว็บนี้ |
| 413 | ข้อมูลยาวเกินไป |
| 500 ขึ้นไป | ระบบขัดข้องชั่วคราว (ค่าที่กรอกไว้ยังอยู่) |
| `fetch` reject (`TypeError`) | เชื่อมต่อเซิร์ฟเวอร์ไม่ได้ |

`POST /sessions` ไม่เคยตอบ 422: รหัสยาวเกินหรืออีเมลว่างก็ได้ 401 เหมือนกัน เพื่อไม่ให้ใบ้อะไร

ฟอร์มใช้ `noValidate` และไม่ใส่ `maxLength` ที่รหัสผ่าน (เบราว์เซอร์จะตัดข้อความที่ paste โดยไม่บอก) และไม่ `trim` รหัสผ่าน

**ไม่ abort POST/DELETE** แบบที่ทำกับ GET: การยกเลิกฝั่งเบราว์เซอร์ย้อนสิ่งที่ server ทำไปแล้วไม่ได้

React 19 มี `useActionState` และ form action ให้ใช้แทน `onSubmit` ได้ บทนี้ใช้ `onSubmit` ให้เหมือนโค้ดเดิม

## 7. Vite proxy กับ CrossOriginProtection

หน้าเว็บอยู่ที่ `localhost:5173` และเรียก `/api/...` ของตัวเอง เบราว์เซอร์จึงส่ง `Sec-Fetch-Site: same-origin`

Go ตรวจตามลำดับนี้ (จาก `net/http/csrf.go`):

1. `GET`, `HEAD`, `OPTIONS` ผ่าน
2. มี `Sec-Fetch-Site`: ผ่านเฉพาะ `same-origin` หรือ `none`
3. ไม่มี: ไม่มี `Origin` ก็ผ่าน; มี `Origin` ต้องตรงกับ `Host`

ข้อ 3 คือเหตุผลที่ **ห้ามตั้ง `changeOrigin: true`** ใน `vite.config.ts`: proxy จะเปลี่ยน `Host` เป็นที่อยู่ของ API และเบราว์เซอร์เก่าจะโดน 403

ผลที่รันจริง (`DELETE /api/sessions/current`):

| header | ผล |
|---|---|
| ไม่มี / `Sec-Fetch-Site: same-origin` / `Origin` ตรง | 204 |
| `Sec-Fetch-Site: cross-site` หรือ `Origin: http://evil.example` | 403 |
| `Origin` ของเว็บ แต่ยิงตรงเข้า API (จำลอง `changeOrigin`) | 403 |

ใน Chrome และ Edge: ฟอร์มจากหน้า `http://127.0.0.1:5174` ที่ submit มาที่ `localhost` ได้ 403 `cross-origin request rejected` และ cookie `Secure` บน `http://localhost` ใช้งานได้ (login, reload, logout)

## 8. Test

- `tests/test-utils.tsx`: `stubFetch` ตอบ `/api/me` แยก และไม่บันทึกใน mock ไม่อย่างนั้น `/me` จะปนกับ assertion เรื่อง "request ล่าสุด"
- `me` เป็นฟังก์ชัน จึงจำลอง "ก่อน login ได้ 401 หลัง login ได้ 200" ได้
- 204 ต้องสร้างด้วย `new Response(null, { status: 204 })` ใส่ body จะ throw
- ตรวจว่าไม่เขียน Web Storage ด้วย `vi.spyOn(Storage.prototype, "setItem")`
- ทดสอบสถานะ pending ด้วย promise ที่ไม่มีวัน resolve

## 9. Common Mistakes

- เก็บ token หรือ user ใน `localStorage`
- ถือว่า `/me` 401 เป็น error แล้วขึ้นกล่องแดงให้ผู้ใช้ที่ยังไม่ login
- เคลียร์ UI ตอน logout ล้มเหลว
- `trim()` รหัสผ่าน
- ตั้ง `changeOrigin: true` เพราะเห็นใน tutorial
- คัดลอกกฎของ server มาตรวจฝั่ง client แล้วค่อย ๆ ไม่ตรงกัน (ตัวเลข 15/128/254 ในข้อความก็ต้องแก้ตาม server)

## 10. ข้อจำกัดด้าน Security

- `<Navigate>` เป็นแค่ความสะดวก ใครก็แก้ JavaScript ได้ การป้องกันจริงอยู่ที่ API
- ยังไม่มี rate limit ที่ `/users` และ `/sessions`
- 409 ทำให้รู้ได้ว่าอีเมลไหนสมัครแล้ว
- logout หรือ session หมดอายุจากแท็บอื่น หน้านี้ไม่รู้จนกว่าจะ reload
- กด Back อาจเห็น header เก่าจาก back/forward cache (ยังไม่ได้ลอง)

## 11. Exercise — กลับไปหน้าเดิมหลัง login

จาก `/products/p1` กด "เข้าสู่ระบบ" แล้ว login ต้องกลับมาที่ `/products/p1`

1. เขียน test ก่อน
2. ให้ link ใน `UserMenu` ส่งที่อยู่ปัจจุบันไปใน `state`
3. ให้ `LoginPage` redirect ไปที่นั่น โดยตรวจค่าก่อน

คำใบ้: `useLocation()` ให้ `pathname` และ `search` คิดต่อว่าถ้าวันหนึ่งย้ายค่านี้ไปเป็น `?next=` ใน URL จะเกิดอะไรขึ้นได้

<details>
<summary>เฉลย (ลองทำเองก่อน)</summary>

`auth/UserMenu.tsx`:

```tsx
const { pathname, search } = useLocation();
// ...
<Link to="/login" state={{ from: pathname + search }} className={link}>เข้าสู่ระบบ</Link>
```

`auth/AuthPages.tsx`: เพิ่ม `from?: unknown` ในชนิดของ `passed` แล้วเขียน `safeFrom` ไว้ในไฟล์ใหม่ `auth/safeFrom.ts` (ไฟล์ component ควร export แต่ component เพื่อให้ Fast Refresh ทำงาน)

```tsx
if (state.status === "user") return <Navigate to={safeFrom(passed.from)} replace />;
```

`auth/safeFrom.ts`:

```ts
const forms = ["/login", "/register"];

/**
 * Picks where to go after login.
 * @param from - the path the login link came from; any value
 * @returns the normalized path when it stays on this site and is not a form page, otherwise "/"
 */
export function safeFrom(from: unknown): string {
  if (typeof from !== "string" || !from.startsWith("/")) return "/";
  const url = parsePath(from);
  if (url?.origin !== window.location.origin) return "/";
  // "/..//evil.com" stays here but normalizes to "//evil.com", which would leave.
  if (url.pathname.startsWith("//") || isForm(url.pathname)) return "/";
  return url.pathname + url.search + url.hash;
}

/**
 * Parses from the way the browser would.
 * @param from - a string starting with "/"
 * @returns the URL, or null when it does not parse ("//[" is a broken host)
 */
function parsePath(from: string): URL | null {
  try {
    return new URL(from, window.location.origin);
  } catch {
    return null; // throwing here would blank the login page during render
  }
}

/**
 * @param pathname - a parsed path
 * @returns true when the router would show a form page for it ("/Login/" too)
 */
function isForm(pathname: string): boolean {
  return forms.includes(pathname.toLowerCase().replace(/\/+$/, ""));
}
```

**ทำไมไม่ตรวจข้อความเอง:** รุ่นแรกของเฉลยตรวจแค่ `startsWith("//")` กับ `\` และพลาด `"/\t/evil.com"` (เบราว์เซอร์ตัด tab และขึ้นบรรทัดใหม่ทิ้งจาก URL จึงกลายเป็น `//evil.com`) ให้ `new URL()` แปลความหมายก่อน แล้วค่อยตัดสิน

Test:

```ts
test.each(["//evil.com", "/\\evil.com", "/\t/evil.com", "/..//evil.com", "https://evil.com", "//[", "/login", 5])("safeFrom rejects %j", (from) => {
  expect(safeFrom(from)).toBe("/");
});
```

ถ้าไม่ตรวจค่า และค่ามาจาก URL ผู้โจมตีส่งลิงก์ที่ login แล้วพาไปเว็บปลอมได้ (open redirect)

ข้อจำกัดที่เหลือ: ถ้าไปทาง "สมัครบัญชีใหม่" ก่อน ค่า `from` จะหาย และหลัง login จะไปหน้า `/`

</details>

## 12. Knowledge Check

1. ทำไม `/me` 401 จึงไม่แสดงกล่อง error
2. `changeOrigin: true` ทำให้อะไรพัง และพังกับใคร
3. ทำไม logout ล้มเหลวแล้วห้ามลบชื่อผู้ใช้จากหน้าจอ
4. JavaScript อ่าน token ไม่ได้ แล้ว request หลัง login พิสูจน์ตัวได้อย่างไร

## 13. แหล่งอ้างอิง

- `net/http/csrf.go` ของ Go 1.27.4 (อ่านจาก GOROOT)
- พฤติกรรม cookie ของเบราว์เซอร์มาจากการรันจริงด้านบน ไม่ได้เปิดเอกสารของ MDN หรือผู้ผลิตเบราว์เซอร์
