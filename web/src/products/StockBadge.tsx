import type { Product } from "../api/products";
import { useMessages } from "../shared/preferences";

/**
 * Says whether a product can be bought. Text carries the meaning, not only color.
 * @param props.product - the product
 * @returns a badge with the units left, or "out of stock"
 */
export function StockBadge({ product }: Readonly<{ product: Product }>) {
  const t = useMessages();
  const color = product.in_stock
    ? "bg-emerald-50 dark:bg-emerald-950 text-emerald-700 dark:text-emerald-300"
    : "bg-stone-100 dark:bg-stone-800 text-stone-600 dark:text-stone-400";
  return (
    <span className={`rounded-full px-3 py-0.5 text-sm ${color}`}>
      {product.in_stock ? t.stockBadge(product.stock) : t.soldOut}
    </span>
  );
}
