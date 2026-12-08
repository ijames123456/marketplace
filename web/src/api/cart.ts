// Mirrors api/openapi.yaml. TypeScript types disappear at runtime: they do NOT
// check what the server actually sends.
//
// No function takes a user: the API reads the owner from the session cookie.

import { apiError, sendJSON } from "./client";
import type { Product } from "./products";

/** One product in the cart. */
export interface CartLine {
  product: Product;
  quantity: number;
  subtotal_satang: number;
}

/** The most units one line may hold; the server enforces it. */
export const maxQuantity = 99;

/** The most different products one cart may hold; the server enforces it. */
export const maxLines = 20;

/** The whole cart. Every cart request answers with it. */
export interface Cart {
  items: CartLine[];
  total_satang: number;
}

/**
 * @param productId - the product the line is about
 * @returns the URL of that cart line, with the ID encoded
 */
const itemURL = (productId: string) => `/api/cart/items/${encodeURIComponent(productId)}`;

/**
 * @param res - the response of a cart request
 * @returns the cart in its body
 * @throws ApiError on any non-2xx status
 */
async function cartOf(res: Response): Promise<Cart> {
  if (!res.ok) throw await apiError(res);
  return (await res.json()) as Cart;
}

/**
 * Loads the cart of the logged-in user.
 * @param signal - aborts the request when the caller no longer needs it
 * @returns the cart
 * @throws ApiError on any non-2xx status
 */
export async function fetchCart(signal: AbortSignal): Promise<Cart> {
  return cartOf(await fetch("/api/cart", { signal }));
}

/**
 * Sets (does not add to) the quantity of one product, so sending it twice is safe.
 * @param productId - the product
 * @param quantity - the units the cart should hold, 1-99
 * @returns the new cart
 * @throws ApiError on any non-2xx status (409 not enough stock)
 */
export async function setCartQuantity(productId: string, quantity: number): Promise<Cart> {
  return cartOf(await sendJSON("PUT", itemURL(productId), { quantity }));
}

/**
 * Takes one product out of the cart.
 * @param productId - the product
 * @returns the new cart
 * @throws ApiError on any non-2xx status
 */
export async function removeCartItem(productId: string): Promise<Cart> {
  return cartOf(await fetch(itemURL(productId), { method: "DELETE" }));
}
