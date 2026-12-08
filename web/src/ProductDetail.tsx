import { Link, useLocation, useParams } from "react-router";
import { formatSatang } from "./format";
import { useProduct } from "./useProduct";

export function ProductDetailPage() {
  const { id = "" } = useParams(); // Vue: useRoute().params.id
  // The list puts its query string in the history state. Opening this URL directly
  // gives no state, so the link then goes to the unfiltered list.
  const search: string = useLocation().state?.search ?? "";
  // React Router reuses the component when only :id changes, as Vue Router does.
  // The key forces a fresh one, so the previous product never flashes.
  return (
    <>
      <p>
        <Link to={{ pathname: "/", search }}>← กลับไปรายการสินค้า</Link>
      </p>
      <ProductDetail key={id} id={id} />
    </>
  );
}

function ProductDetail({ id }: { id: string }) {
  const { state, retry } = useProduct(id);

  switch (state.status) {
    case "loading":
      return <p role="status">กำลังโหลด…</p>;
    case "missing":
      return <p>ไม่พบสินค้านี้</p>;
    case "error":
      return (
        <p role="alert">
          โหลดไม่สำเร็จ: {state.error} <button onClick={retry}>ลองใหม่</button>
        </p>
      );
    case "ready": {
      const p = state.product;
      return (
        <article>
          <h2>{p.name}</h2>
          <p>{p.description}</p>
          <p>
            <strong>{formatSatang(p.price_satang)}</strong>
          </p>
          <p>{p.in_stock ? `เหลือ ${p.stock}` : "สินค้าหมด"}</p>
        </article>
      );
    }
  }
}
