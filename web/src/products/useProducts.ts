import { useEffect, useState } from "react";
import { unlessAborted } from "../shared/abortable";
import { fetchProducts, type Product, type ProductPage } from "../api/products";
import { errorMessage } from "../shared/errorMessage";

type Status = "loading" | "ready" | "error";

/**
 * Loads search results page by page.
 * A custom hook is React's counterpart of a Vue composable.
 * q and inStock must stay the same for the life of the component that calls it:
 * the caller remounts it (with `key`) when the filters change.
 * @param q - the search text
 * @param inStock - whether only products in stock are listed
 * @returns the items so far, status, error text, hasMore, loadMore() and retry()
 */
export function useProducts(q: string, inStock: boolean) {
  const [items, setItems] = useState<Product[]>([]);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [status, setStatus] = useState<Status>("loading");
  const [error, setError] = useState("");
  // Which page to fetch. A new object (even with the same cursor) fetches again.
  const [request, setRequest] = useState<{ cursor: string | null }>({ cursor: null });

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    fetchProducts({ q, inStock, cursor: request.cursor }, signal)
      .then(
        unlessAborted(signal, (page: ProductPage) => {
          setItems((old) => mergeItems(old, page.items, request.cursor));
          setNextCursor(page.next_cursor);
          setStatus("ready");
        }),
      )
      .catch(
        unlessAborted(signal, (err: unknown) => {
          setError(errorMessage(err));
          setStatus("error");
        }),
      );
    // Cleanup: runs before the next effect and on unmount, so a late response
    // from an old request cannot overwrite newer results.
    return () => controller.abort();
  }, [q, inStock, request]);

  /**
   * Fetches the page that starts at cursor.
   * @param cursor - the cursor to send; null = first page
   */
  function load(cursor: string | null) {
    setStatus("loading");
    setRequest({ cursor });
  }

  return {
    items,
    status,
    error,
    hasMore: nextCursor !== null,
    loadMore: () => load(nextCursor),
    retry: () => load(request.cursor),
  };
}

/**
 * Combines the items already shown with a newly fetched page.
 * Never push() into state: React compares references, so build a new array.
 * @param old - the items shown so far
 * @param items - the items of the page that just arrived
 * @param cursor - the cursor that page was fetched with; null = first page
 * @returns a new array: old followed by items, or only items for the first page
 */
function mergeItems(old: Product[], items: Product[], cursor: string | null): Product[] {
  return cursor ? [...old, ...items] : items;
}
