// Mirrors api/openapi.yaml. TypeScript types disappear at runtime: they do NOT
// check what the server actually sends.
export interface Product {
  id: string;
  name: string;
  description: string;
  price_satang: number;
  stock: number;
  in_stock: boolean;
}

// One page of GET /products. next_cursor is null on the last page.
export interface ProductPage {
  items: Product[];
  next_cursor: string | null;
}

// What useProducts asks for; cursor null = first page.
export interface SearchQuery {
  q: string;
  inStock: boolean;
  cursor: string | null;
}

/**
 * Fetches one page of products.
 * @param query - search text, in-stock filter and cursor; empty values are not sent
 * @param signal - aborts the request when the caller no longer needs it
 * @returns the page as the server sent it
 * @throws Error with the Problem Details message on any non-2xx status
 */
export async function fetchProducts(query: SearchQuery, signal: AbortSignal): Promise<ProductPage> {
  const params = new URLSearchParams(); // escapes &, #, Thai text and so on
  if (query.q) params.set("q", query.q);
  if (query.inStock) params.set("in_stock", "true");
  if (query.cursor) params.set("cursor", query.cursor); // opaque: send back as received

  const res = await fetch(`/api/products?${params}`, { signal });
  // fetch only rejects on network failure; 4xx and 5xx arrive here.
  if (!res.ok) throw new Error(await problemMessage(res));
  return (await res.json()) as ProductPage;
}

/**
 * Fetches one product by ID.
 * null means "no such product": an expected answer, not a failure to retry.
 * @param id - the product ID, taken from the URL
 * @param signal - aborts the request when the caller no longer needs it
 * @returns the product, or null on 404
 * @throws Error with the Problem Details message on any other non-2xx status
 */
export async function fetchProduct(id: string, signal: AbortSignal): Promise<Product | null> {
  // The id comes from the address bar: encode it so "/" or "?" cannot change the path.
  const res = await fetch(`/api/products/${encodeURIComponent(id)}`, { signal });
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(await problemMessage(res));
  return (await res.json()) as Product;
}

/**
 * Builds the message shown for a failed response.
 * The API answers errors as Problem Details, but a proxy in between may not.
 * @param res - the non-2xx response; its body is consumed
 * @returns the "detail" member, or a generic message with the HTTP status
 */
async function problemMessage(res: Response): Promise<string> {
  return (await readDetail(res)) ?? `request failed (HTTP ${res.status})`;
}

/**
 * Reads the body of res as JSON and extracts its "detail" member.
 * @param res - the response whose body is read
 * @returns the detail text, or null when the body is not JSON or has no string detail
 */
async function readDetail(res: Response): Promise<string | null> {
  try {
    return detailOf(await res.json());
  } catch {
    return null; // not JSON: fall through to the generic message
  }
}

/**
 * Picks the Problem Details "detail" member out of a parsed body.
 * @param body - any parsed JSON value
 * @returns body.detail when it is a string (even ""), otherwise null
 */
function detailOf(body: unknown): string | null {
  if (typeof body === "object" && body !== null && "detail" in body && typeof body.detail === "string") {
    return body.detail;
  }
  return null;
}
