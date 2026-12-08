---
id: w2-07-react-product-list
phase: frontend
week: 2
title: "React สำหรับคนรู้ Vue: หน้ารายการสินค้าพร้อมโหลดเพิ่ม"
tier: must
estimated_hours: 4
prerequisites: [w1-05-pagination]
capstone_milestone: M1
outcome: "web/ แสดงสินค้าจาก Go API, ค้นหา, กรอง in_stock, โหลดหน้าถัดไปด้วย next_cursor และมี test"
tested_with: "Node 26.14.0 · React 19.3.1 · TypeScript 7.0.2 · Vite 8.4.2 · Vitest 5.1.2"
last_verified: 2026-12-08
---

# บทที่ 7 — React เทียบ Vue

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| `npm test` (3 กรณี: โหลดเพิ่ม, ค้นหาใหม่, error แล้วลองใหม่) | ✅ |
| `npm run build` (รวม type check) | ✅ |
| หน้าเว็บ + Vite proxy + Go API (memory store) ใน Edge แบบ headless | ✅ เห็นสินค้า 3 รายการ |
| ปุ่ม "โหลดเพิ่ม" กับ API จริงในเบราว์เซอร์ | ⚠️ ยังไม่ได้ลอง (seed มี 3 ชิ้น น้อยกว่าหนึ่งหน้า) มีแค่ test ที่จำลอง `fetch` |
| เฉลย Exercise | ✅ ใส่ใน `web/` แล้วตามคำขอผู้เรียน (`npm test` 4 กรณี, `npm run build`) |

## 1. Learning Objectives

1. แปลงความคิดจาก Vue เป็น React: state, event, effect, composable
2. อธิบายได้ว่าทำไม React ต้องสร้าง array ใหม่ แทนการ `push`
3. ใช้ `useEffect` พร้อม cleanup เพื่อกัน response เก่าทับผลใหม่
4. จัดการสถานะ loading / error / empty
5. รู้ขอบเขตของ TypeScript: ตรวจตอนเขียน ไม่ได้ตรวจข้อมูลตอนรัน

## 2. รันก่อน

ใช้สอง terminal:

```bash
cd api && go run ./cmd/api              # :8080
cd web && npm install && npm run dev    # เปิด URL ที่ Vite แสดง
```

ถ้า API อยู่พอร์ตอื่น: `API_URL=http://localhost:18080 npm run dev` (Git Bash)

**ทำไมไม่ต้องตั้ง CORS:** เบราว์เซอร์เรียก `/api/products` ที่ Vite แล้ว Vite ส่งต่อให้ Go ([vite.config.ts](../web/vite.config.ts)) proxy นี้มีเฉพาะตอนพัฒนา ตอน deploy ต้องจัดเรื่องนี้ใหม่ (W8)

## 3. ตารางเทียบ Vue → React

| Vue (Composition API) | React | ข้อควรระวัง |
|---|---|---|
| `const q = ref('')` | `const [q, setQ] = useState('')` | อ่านค่าตรง ๆ ไม่มี `.value`; เปลี่ยนผ่าน setter |
| `v-model="draft"` | `value={draft} onChange={...}` | เขียนสองทิศเอง |
| `@submit.prevent` | `onSubmit` + `event.preventDefault()` | |
| `v-if` | `{cond && <p/>}` | ถ้า `cond` เป็นเลข `0` จะแสดง "0" ให้ใช้ boolean |
| `v-for` + `:key` | `items.map(...)` + `key` | |
| `{{ text }}` | `{text}` | escape ให้ทั้งคู่ |
| composable `useX()` | custom hook `useX()` | hook ต้องเรียกบนสุดของ component ห้ามอยู่ใน `if` หรือ loop |
| `watch` / `onUnmounted` | `useEffect` + ฟังก์ชัน cleanup | ต้องระบุ dependency เอง |
| `:key` เพื่อ reset component | `key` | ใช้แบบเดียวกัน |

**ความต่างที่ใหญ่ที่สุด:** Vue ติดตามการเปลี่ยนค่าให้อัตโนมัติ ส่วน React เรียกฟังก์ชัน component **ใหม่ทั้งตัว** เมื่อ state เปลี่ยน และรู้ว่าเปลี่ยนจากการเทียบ reference

```ts
items.push(...page.items);            // ❌ array ตัวเดิม React ไม่ render ใหม่
setItems((old) => [...old, ...page.items]);  // ✅
```

## 4. โครงสร้าง `web/src` และ `web/tests`

| ไฟล์ | หน้าที่ | เทียบกับฝั่ง Go |
|---|---|---|
| `api/client.ts` | `ApiError` และการอ่าน Problem Details | |
| `api/products.ts` | type และ `fetch` | สัญญาเดียวกับ `openapi.yaml` |
| `products/useProducts.ts` | state ของการแบ่งหน้า | |
| `products/ProductResults.tsx` | แสดงผลและสถานะ | |
| `products/ProductListPage.tsx` | ฟอร์มค้นหา | |
| `tests/App.test.tsx` | test จากมุมผู้ใช้ | |

อ่านตามลำดับนี้

## 5. จุดสำคัญในโค้ด

### 5.1 `fetch` ไม่ throw เมื่อได้ 4xx/5xx
ต้องเช็ก `res.ok` เอง แล้วอ่าน `detail` จาก Problem Details ที่ API ส่งมา

### 5.2 Effect ต้อง cleanup
```ts
useEffect(() => {
  const controller = new AbortController();
  fetchProducts(query, controller.signal).then(/* ... */);
  return () => controller.abort();
}, [q, inStock, request]);
```
คล้าย `context.WithCancel` ในบทที่ 2: ผู้เริ่มงานเป็นคนยกเลิก ใน dev `StrictMode` จะ mount → cleanup → mount เพื่อจับ effect ที่ลืมเก็บกวาด ถ้าเห็น request ถูกยกเลิกหนึ่งครั้งใน Network tab ถือว่าปกติ

### 5.3 Reset ด้วย `key`
เมื่อคำค้นเปลี่ยน ต้องล้าง items และ cursor แทนที่จะ reset ทีละตัว เราให้ `key` เปลี่ยน React จะทิ้ง component เก่าแล้วสร้างใหม่

### 5.4 Cursor
ส่ง `next_cursor` กลับตามที่ได้ ปุ่ม "โหลดเพิ่ม" แสดงเมื่อไม่เป็น `null` และซ่อนระหว่างโหลด จึงกดซ้ำไม่ได้

### 5.5 TypeScript ไม่ใช่ validation
`(await res.json()) as ProductPage` คือการ **บอก** compiler ไม่ได้ตรวจ ถ้า API เปลี่ยนชื่อฟิลด์ build ยังผ่านแต่หน้าจอพัง ต่างจาก Go ที่ `DisallowUnknownFields` ตรวจตอนรัน

## 6. Common Mistakes

| ความผิดพลาด | อาการ |
|---|---|
| แก้ state ตรง ๆ (`push`) | หน้าจอไม่อัปเดต |
| ใช้ index เป็น `key` | state ของแถวสลับกันเมื่อรายการเปลี่ยน |
| ลืม dependency ของ effect | ใช้ค่าเก่า |
| ลืม cleanup | ผลค้นหาเก่าโผล่ทับ |
| ต่อ query string ด้วยมือ | คำค้นที่มี `&` หรือ `#` เพี้ยน ใช้ `URLSearchParams` |

## 7. Security

- คำอธิบายสินค้าเป็นข้อมูลจากภายนอก `{p.description}` ถูก escape แล้ว **อย่าใช้ `dangerouslySetInnerHTML`** (คือ `v-html` ของ React)
- ตัวแปรที่ขึ้นต้นด้วย `VITE_` ถูกฝังในไฟล์ที่ส่งให้เบราว์เซอร์ ห้ามใส่ secret

## 8. Exercise — ค้นหาระหว่างพิมพ์ (debounce)

**โจทย์:** ค้นหาเองเมื่อหยุดพิมพ์ 300 ms โดยพิมพ์ `usb` ต้องไม่ยิง request ของ `u` และ `us` ปุ่มค้นหายังใช้ได้

1. เขียน test ใน `tests/App.test.tsx` ก่อน แล้วรันให้เห็นว่าล้ม
2. แก้ `ProductListPage.tsx`

**คำใบ้:** effect + `setTimeout` + cleanup

<details><summary>เฉลย</summary>

```ts
useEffect(() => {
  const timer = setTimeout(() => setQ(draft.trim()), 300);
  return () => clearTimeout(timer);
}, [draft]);
```
อย่าลืม import `useEffect`

```ts
test("typing searches without pressing the button, once", async () => {
  const mock = stubFetch((p) => reply({ items: [product("p1", p.get("q") ?? "Everything")], next_cursor: null }));
  renderApp();
  await screen.findByText("Everything");
  const input = screen.getByLabelText("ค้นหาสินค้า");
  for (const value of ["u", "us", "usb"]) fireEvent.change(input, { target: { value } });
  await screen.findByText("usb");
  const sent = mock.mock.calls.map((c) => new URL(c[0], "http://x").searchParams.get("q")).filter(Boolean);
  expect(new Set(sent)).toEqual(new Set(["usb"]));
});
```
</details>

## 9. Knowledge Check

**1. ทำไม `items.push()` ไม่ทำให้หน้าจอเปลี่ยน**
<details><summary>เฉลย</summary>reference ยังเป็นตัวเดิม และไม่ได้เรียก setter React จึงไม่รู้ว่าต้อง render ใหม่</details>

**2. ผู้ใช้ค้น "a" แล้วค้น "b" ทันที response ของ "a" มาถึงทีหลัง เกิดอะไรขึ้น**
<details><summary>เฉลย</summary>ไม่กระทบ component ของ "a" ถูกทิ้งเพราะ key เปลี่ยน cleanup จึง abort request นั้น</details>

**3. `as ProductPage` ป้องกันข้อมูลผิดรูปได้ไหม**
<details><summary>เฉลย</summary>ไม่ได้ type ถูกลบตอน build ถ้าต้องตรวจจริงต้องเขียนโค้ดตรวจหรือใช้ schema library</details>

## 10. References

เนื้อหา React/TypeScript ในบทนี้มาจากความรู้ของผมและผลที่รันจริง **ไม่ได้เปิดอ่านเอกสารใน session นี้** อ่านต่อที่ https://react.dev/learn (หัวข้อ "You Might Not Need an Effect" และ "Preserving and Resetting State")

---

**บทถัดไป:** บทที่ 8 — Router และหน้ารายละเอียดสินค้า หรือ integration test + contract test ของ OpenAPI ตามที่ค้างใน W2
