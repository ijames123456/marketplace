import { useEffect, useState } from "react";
import { fetchProducts, type Product } from "./api";

type Status = "loading" | "ready" | "error";

// A custom hook is React's counterpart of a Vue composable.
// q and inStock must stay the same for the life of the component that calls it:
// the caller remounts it (with `key`) when the filters change.
export function useProducts(q: string, inStock: boolean) {
  const [items, setItems] = useState<Product[]>([]);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [status, setStatus] = useState<Status>("loading");
  const [error, setError] = useState("");
  // Which page to fetch. A new object (even with the same cursor) fetches again.
  const [request, setRequest] = useState<{ cursor: string | null }>({ cursor: null });

  useEffect(() => {
    const controller = new AbortController();
    fetchProducts({ q, inStock, cursor: request.cursor }, controller.signal)
      .then((page) => {
        if (controller.signal.aborted) return;
        // Never push() into state: React compares references, so build a new array.
        setItems((old) => (request.cursor ? [...old, ...page.items] : page.items));
        setNextCursor(page.next_cursor);
        setStatus("ready");
      })
      .catch((err: unknown) => {
        if (controller.signal.aborted) return;
        setError(err instanceof Error ? err.message : String(err));
        setStatus("error");
      });
    // Cleanup: runs before the next effect and on unmount, so a late response
    // from an old request cannot overwrite newer results.
    return () => controller.abort();
  }, [q, inStock, request]);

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
