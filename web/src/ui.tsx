// Shared looks. Vue would use scoped CSS classes; with Tailwind the reuse is a
// component, or a string of utilities when only the class list repeats.
import type { ReactNode } from "react";
import type { Product } from "./api";

/** The keyboard focus outline, shared by everything clickable. */
export const focusRing = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600";
/** The centered page width, shared by the header and the content. */
export const container = "mx-auto max-w-5xl px-4";
/** The white bordered box behind the search form and products. */
export const surface = "rounded-xl border border-stone-200 bg-white";
/** A text link. A string, not a component, so <Link> keeps all its own props. */
export const link = `inline-block py-2 font-medium text-indigo-600 hover:text-indigo-700 ${focusRing}`;
/** A text box. The caller adds its own width rules. */
export const input = `min-h-10 w-full rounded-lg border border-stone-500 px-3 placeholder:text-stone-500 ${focusRing}`;
/** The red box behind every error message. */
export const alertBox = "rounded-xl border border-red-200 bg-red-50 p-4 text-red-700";
/** The primary (filled) button. */
export const button = `min-h-10 rounded-lg bg-indigo-600 px-4 font-medium text-white hover:bg-indigo-700 disabled:opacity-60 ${focusRing}`;
/** The secondary (outlined) button. */
export const outlineButton = `min-h-10 rounded-lg border border-indigo-600 bg-white px-4 font-medium text-indigo-600 hover:bg-indigo-50 disabled:opacity-60 ${focusRing}`;

/**
 * Says whether a product can be bought. Text carries the meaning, not only color.
 * @param props.product - the product
 * @returns a badge with the units left, or "out of stock"
 */
export function StockBadge({ product }: { product: Product }) {
  const color = product.in_stock ? "bg-emerald-50 text-emerald-700" : "bg-stone-100 text-stone-600";
  return (
    <span className={`rounded-full px-3 py-0.5 text-sm ${color}`}>
      {product.in_stock ? `เหลือ ${product.stock}` : "สินค้าหมด"}
    </span>
  );
}

/**
 * The loading indicator.
 * @returns a status message with a decorative spinner
 */
export function Loading() {
  return (
    <p role="status" className="py-8 text-center text-stone-600">
      <span
        aria-hidden="true"
        className="mr-2 inline-block size-4 animate-spin rounded-full border-2 border-indigo-600 border-t-transparent align-middle motion-reduce:animate-none"
      />
      กำลังโหลด…
    </p>
  );
}

/**
 * A failed load with a way to try again.
 * @param props.error - the message to show
 * @param props.onRetry - called when the user asks to retry
 * @returns an alert box
 */
export function LoadError({ error, onRetry }: { error: string; onRetry: () => void }) {
  return (
    <div role="alert" className={`${alertBox} mt-4 flex flex-wrap items-center justify-between gap-3`}>
      <p>โหลดไม่สำเร็จ: {error}</p>
      <button onClick={onRetry} className={outlineButton}>
        ลองใหม่
      </button>
    </div>
  );
}

/**
 * The box for "nothing here": no results, unknown product or unknown page.
 * @param props.children - the message (children is Vue's default slot)
 * @returns a centered box
 */
export function Notice({ children }: { children: ReactNode }) {
  return (
    <div className="rounded-xl border border-dashed border-stone-300 p-8 text-center text-stone-600">{children}</div>
  );
}
