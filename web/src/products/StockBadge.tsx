import type { Product } from "../api/products";

/**
 * Says whether a product can be bought. Text carries the meaning, not only color.
 * @param props.product - the product
 * @returns a badge with the units left, or "out of stock"
 */
export function StockBadge({ product }: Readonly<{ product: Product }>) {
  const color = product.in_stock ? "bg-emerald-50 text-emerald-700" : "bg-stone-100 text-stone-600";
  return (
    <span className={`rounded-full px-3 py-0.5 text-sm ${color}`}>
      {product.in_stock ? `เหลือ ${product.stock}` : "สินค้าหมด"}
    </span>
  );
}
