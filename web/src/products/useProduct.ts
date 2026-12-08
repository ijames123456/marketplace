import { useEffect, useState } from "react";
import { unlessAborted } from "../shared/abortable";
import { fetchProduct, type Product } from "../api/products";
import { errorMessage } from "../shared/errorMessage";

// One state value instead of several: "ready without a product" cannot happen.
type State =
  | { status: "loading" }
  | { status: "ready"; product: Product }
  | { status: "missing" }
  | { status: "error"; error: string };

/**
 * Loads one product and lets the caller retry after an error.
 * id must stay the same for the life of the caller, which remounts on a new id.
 * @param id - the product ID
 * @returns state (loading, ready, missing or error) and retry()
 */
export function useProduct(id: string) {
  const [state, setState] = useState<State>({ status: "loading" });
  const [attempt, setAttempt] = useState(0); // changing it runs the effect again

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    // unlessAborted drops a response that arrives after the cleanup below.
    fetchProduct(id, signal)
      .then(unlessAborted(signal, (product: Product | null) => setState(loadedState(product))))
      .catch(unlessAborted(signal, (err: unknown) => setState({ status: "error", error: errorMessage(err) })));
    return () => controller.abort();
  }, [id, attempt]);

  /** Goes back to loading and fetches the product again. */
  function retry() {
    setState({ status: "loading" });
    setAttempt((n) => n + 1);
  }

  return { state, retry };
}

/**
 * Maps the answer of fetchProduct to a state.
 * @param product - the product, or null when the server said 404
 * @returns a "ready" state with the product, or the "missing" state
 */
function loadedState(product: Product | null): State {
  return product ? { status: "ready", product } : { status: "missing" };
}
