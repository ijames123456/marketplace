import { useProducts } from "./useProducts";

const baht = new Intl.NumberFormat("th-TH", { style: "currency", currency: "THB" });

export function ProductResults({ q, inStock }: { q: string; inStock: boolean }) {
  const { items, status, error, hasMore, loadMore, retry } = useProducts(q, inStock);

  return (
    <section>
      {status === "ready" && items.length === 0 && <p>ไม่พบสินค้า</p>}

      <ul className="products">
        {items.map((p) => (
          // key must identify the item, not its position.
          <li key={p.id}>
            <h2>{p.name}</h2>
            {/* {text} is escaped by React, like {{ }} in Vue. */}
            <p>{p.description}</p>
            <strong>{baht.format(p.price_satang / 100)}</strong>
            <span>{p.in_stock ? `เหลือ ${p.stock}` : "สินค้าหมด"}</span>
          </li>
        ))}
      </ul>

      {status === "loading" && <p role="status">กำลังโหลด…</p>}
      {status === "error" && (
        <p role="alert">
          โหลดไม่สำเร็จ: {error} <button onClick={retry}>ลองใหม่</button>
        </p>
      )}
      {status === "ready" && hasMore && <button onClick={loadMore}>โหลดเพิ่ม</button>}
    </section>
  );
}
