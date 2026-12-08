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

export interface ProductPage {
  items: Product[];
  next_cursor: string | null;
}

export interface SearchQuery {
  q: string;
  inStock: boolean;
  cursor: string | null;
}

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

// null means "no such product": an expected answer, not a failure to retry.
export async function fetchProduct(id: string, signal: AbortSignal): Promise<Product | null> {
  // The id comes from the address bar: encode it so "/" or "?" cannot change the path.
  const res = await fetch(`/api/products/${encodeURIComponent(id)}`, { signal });
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(await problemMessage(res));
  return (await res.json()) as Product;
}

// The API answers errors as Problem Details, but a proxy in between may not.
async function problemMessage(res: Response): Promise<string> {
  try {
    const body: unknown = await res.json();
    if (typeof body === "object" && body !== null && "detail" in body && typeof body.detail === "string") {
      return body.detail;
    }
  } catch {
    // not JSON: fall through
  }
  return `request failed (HTTP ${res.status})`;
}
