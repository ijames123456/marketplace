---
id: w2-09-react-router-product-detail
phase: frontend
week: 2
title: "React Router เทียบ Vue Router: หน้ารายละเอียดสินค้า"
tier: must
estimated_hours: 3
prerequisites: [w2-07-react-product-list]
capstone_milestone: M1
outcome: "web/ มี route /products/:id พร้อมสถานะ loading, ไม่พบ, error และมี test"
tested_with: "Node 26.14.0 · React 19.3.1 · React Router 8.5.3 · Vitest 5.1.2 · Vite 8.4.2"
last_verified: 2026-12-08
---

# บทที่ 9 — Router และหน้ารายละเอียดสินค้า

## สถานะการทดสอบ

| ส่วน | สถานะ |
|---|---|
| `npm test` (8 กรณี; 4 กรณีใหม่ล้มก่อนแก้โค้ด) | ✅ |
| `npm run build` (รวม type check) | ✅ |
| `/`, `/products/p1`, `/products/nope`, `/nothing` กับ Go API (memory store) ใน Edge headless | ✅ |
| การคลิกลิงก์ และปุ่ม Back ในเบราว์เซอร์จริง | ⚠️ ยังไม่ได้ลอง (คลิกลิงก์มีแค่ใน test) |
| เฉลย Exercise | ✅ ใส่ใน `web/` แล้วตามคำขอผู้เรียน (11 กรณี, build) |

## 1. Learning Objectives

1. แปลง Vue Router เป็น React Router
2. อ่าน parameter จาก URL และโหลดข้อมูลตามนั้น
3. แยก "ไม่พบ" (404) ออกจาก "พัง" (5xx)
4. ใช้ discriminated union แทน state หลายตัว
5. test หน้าที่มี router

## 2. รันก่อน

```bash
cd api && go run ./cmd/api
cd web && npm install && npm run dev
```

คลิกชื่อสินค้า แล้วลองพิมพ์ `/products/nope` ในช่อง URL

## 3. Vue Router → React Router

| Vue Router | React Router | หมายเหตุ |
|---|---|---|
| `createRouter({ routes })` | `<Routes>` + `<Route>` | route table เป็น JSX ([App.tsx](../web/src/App.tsx)) |
| `createWebHistory()` | `<BrowserRouter>` | อยู่ใน [main.tsx](../web/src/main.tsx) |
| `createMemoryHistory()` | `<MemoryRouter>` | ใช้ใน test |
| `<router-view>` | ตำแหน่งที่วาง `<Routes>` | |
| `<router-link to>` | `<Link to>` | |
| `useRoute().params.id` | `useParams()` | ค่าอาจเป็น `undefined` ตาม type |
| `useRoute().query` | `useSearchParams()` | ใช้ใน Exercise |
| `path: '/:pathMatch(.*)*'` | `path="*"` | หน้าไม่พบ |

บทนี้ใช้แบบ **declarative** ซึ่งใกล้กับที่คุณรู้ที่สุด React Router มีแบบที่มี loader ในตัวด้วย แต่เรายังโหลดข้อมูลเองด้วย hook เพื่อเข้าใจพื้นฐานก่อน

## 4. จุดสำคัญในโค้ด

อ่านตามลำดับ: [App.tsx](../web/src/App.tsx) → [ProductListPage.tsx](../web/src/products/ProductListPage.tsx) → [ProductDetailPage.tsx](../web/src/products/ProductDetailPage.tsx) → [useProduct.ts](../web/src/products/useProduct.ts) → [api/products.ts](../web/src/api/products.ts)

### 4.1 `key={id}`
เมื่อเปลี่ยนจาก `/products/p1` เป็น `/products/p2` React Router ใช้ component ตัวเดิม state เก่าจึงค้าง (Vue Router ก็เป็นแบบนี้) `key={id}` สั่งให้สร้างใหม่

### 4.2 Discriminated union
```ts
type State =
  | { status: "loading" }
  | { status: "ready"; product: Product }
  | { status: "missing" }
  | { status: "error"; error: string };
```
`product` มีได้เฉพาะตอน `ready` เมื่อ `switch (state.status)` แล้ว TypeScript รู้ว่าใน `case "ready"` มี `product` แน่ ๆ ถ้าแยกเป็น `loading`, `error`, `product` สามตัว จะเกิดสถานะที่ขัดกันได้

### 4.3 404 ไม่ใช่ error
`fetchProduct` คืน `null` เมื่อได้ 404 หน้าจอจึงไม่มีปุ่ม "ลองใหม่" เพราะลองกี่ครั้งก็ไม่เจอ แนวคิดเดียวกับ `catalog.ErrNotFound` ในฝั่ง Go

### 4.4 `encodeURIComponent`
`id` มาจากช่อง URL ซึ่งผู้ใช้พิมพ์อะไรก็ได้ ถ้าไม่ encode ตัว `?` หรือ `/` จะเปลี่ยนความหมายของ request

### 4.5 Test
`renderApp("/products/nope")` เริ่มที่หน้านั้นได้ทันที `App` ไม่สร้าง router เอง จึงเปลี่ยนตัว router จากข้างนอกได้ คล้ายการรับ Repository จากข้างนอกในฝั่ง Go

## 5. Common Mistakes

| ความผิดพลาด | อาการ |
|---|---|
| ใช้ `<a href>` แทน `<Link>` | หน้าโหลดใหม่ทั้งแอป state หาย |
| ลืม `key` หรือ dependency `id` | เห็นสินค้าตัวเก่า |
| ใช้ `<Link>` นอก router | test หรือแอป throw error |

## 6. Security

- ข้อมูลสินค้าเป็นข้อมูลจากภายนอก `{p.description}` ถูก escape ให้ อย่าใช้ `dangerouslySetInnerHTML`
- การซ่อน route ในฝั่งเบราว์เซอร์ไม่ใช่การป้องกัน สิทธิ์ต้องตรวจที่ API
- ตอน deploy server ต้องส่ง `index.html` ให้ทุก path ของแอป ไม่อย่างนั้น refresh ที่ `/products/p1` จะได้ 404 (Vite dev ทำให้แล้ว; จัดการใน W8)

## 7. Exercise — เก็บคำค้นไว้ใน URL

**ปัญหา:** ค้น `usb` → คลิกสินค้า → กด Back ของเบราว์เซอร์ คำค้นหาย

**โจทย์:** ให้ `q` และ `in_stock` อยู่ใน URL เช่น `/?q=usb&in_stock=true` เปิด URL นี้ตรง ๆ ต้องได้ช่องค้นหาและผลที่ตรงกัน

1. เขียน test ใน `tests/App.test.tsx` ก่อน แล้วรันให้ล้ม
2. แก้ `ProductListPage` ใน `ProductListPage.tsx`

**คำใบ้**
- `useSearchParams()` แทน `useState` ของ `q` และ `inStock`
- `draft` ยังเป็น state ปกติ โดยมีค่าเริ่มจาก `q`
- ใช้ `{ replace: true }` ไม่อย่างนั้นทุกครั้งที่พิมพ์จะเพิ่ม history

<details><summary>เฉลย</summary>

import `useSearchParams` จาก `react-router` แล้วแทน state สามตัว:

```ts
const [params, setParams] = useSearchParams();
const q = params.get("q") ?? ""; // what was searched: the URL owns it
const inStock = params.get("in_stock") === "true";
const [draft, setDraft] = useState(q); // what is typed

function setParam(name: string, value: string) {
  setParams(
    (old) => {
      const next = new URLSearchParams(old);
      if (value) next.set(name, value);
      else next.delete(name);
      return next;
    },
    { replace: true }, // typing must not fill the history
  );
}
```

แล้วเปลี่ยน
- `setQ(draft.trim())` ทั้งสองที่ เป็น `setParam("q", draft.trim())`
- `setInStock(e.target.checked)` เป็น `setParam("in_stock", e.target.checked ? "true" : "")`

**กับดัก:** updater ของ `setParams` ไม่เหมือนของ `useState` ค่า `old` คือ URL ของ render ที่สร้าง `setParams` ตัวนั้น ไม่ใช่ค่าล่าสุด timer ของ debounce ที่ถือ `setParam` ตัวเก่าจึงลบ checkbox ที่เพิ่งติ๊ก ให้ห่อด้วย `useEffectEvent` ซึ่งเห็น render ล่าสุดเสมอ:

```ts
const searchDraft = useEffectEvent(() => setParam("q", draft.trim()));

useEffect(() => {
  const timer = setTimeout(() => searchDraft(), 300);
  return () => clearTimeout(timer);
}, [draft]);
```

test:

```ts
test("the search comes from the URL", async () => {
  const mock = stubFetch(() => reply({ items: [], next_cursor: null }));
  renderApp("/?q=usb&in_stock=true");
  await screen.findByText("ไม่พบสินค้า");

  expect(screen.getByLabelText<HTMLInputElement>("ค้นหาสินค้า").value).toBe("usb");
  const sent = new URL(mock.mock.lastCall![0], "http://x").searchParams;
  expect([sent.get("q"), sent.get("in_stock")]).toEqual(["usb", "true"]);
});
```

ลิงก์ "← กลับไปรายการสินค้า" ต้องเก็บคำค้นด้วย: `ProductResults` ส่ง `state={{ search }}` (จาก `useLocation()`) ไปกับ `<Link>` แล้ว `ProductDetailPage` ใช้ `<Link to={{ pathname: "/", search }}>` ถ้าเปิดหน้ารายละเอียดตรง ๆ จะไม่มี state ลิงก์จึงไปรายการที่ไม่กรอง
</details>

## 8. Knowledge Check

**1. เอา `key={id}` ออก จะเกิดอะไรเมื่อ id เปลี่ยน**
<details><summary>เฉลย</summary>effect โหลดใหม่เพราะ id เป็น dependency แต่ระหว่างรอยังแสดงสินค้าตัวเก่า</details>

**2. ทำไม 503 มีปุ่มลองใหม่ แต่ 404 ไม่มี**
<details><summary>เฉลย</summary>503 เป็นปัญหาชั่วคราว ส่วน 404 คือคำตอบที่แน่นอน</details>

## 9. References

API ของ React Router ยืนยันจากการ type check และ test จริง **ไม่ได้เปิดอ่านเอกสารใน session นี้** อ่านต่อที่ https://reactrouter.com
