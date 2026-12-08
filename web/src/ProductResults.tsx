import { Link, useLocation } from "react-router";
import { formatSatang } from "./format";
import { useProducts } from "./useProducts";

/**
 * Shows one search's results, with loading, error and "load more" states.
 * @param props.q - the search text (fixed for this component's life)
 * @param props.inStock - whether only products in stock are listed
 * @returns the results section
 */
export function ProductResults({ q, inStock }: { q: string; inStock: boolean }) {
  const { items, status, error, hasMore, loadMore, retry } = useProducts(q, inStock);

  const { search } = useLocation(); // the detail page needs it to link back

  return (
    <section>
      {status === "ready" && items.length === 0 && <p>ไม่พบสินค้า</p>}

      <ul className="products">
        {items.map((p) => (
          // key must identify the item, not its position.
          <li key={p.id}>
            <h2>
              {/* <Link> is <router-link>: it changes the URL without reloading the page. */}
              <Link to={`/products/${encodeURIComponent(p.id)}`} state={{ search }}>{p.name}</Link>
            </h2>
            {/* {text} is escaped by React, like {{ }} in Vue. */}
            <p>{p.description}</p>
            <strong>{formatSatang(p.price_satang)}</strong>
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
