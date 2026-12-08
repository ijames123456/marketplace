import { useEffect, useState } from "react";
import { fetchProduct, type Product } from "./api";

// One state value instead of several: "ready without a product" cannot happen.
type State =
  | { status: "loading" }
  | { status: "ready"; product: Product }
  | { status: "missing" }
  | { status: "error"; error: string };

// id must stay the same for the life of the caller, which remounts on a new id.
export function useProduct(id: string) {
  const [state, setState] = useState<State>({ status: "loading" });
  const [attempt, setAttempt] = useState(0); // changing it runs the effect again

  useEffect(() => {
    const controller = new AbortController();
    fetchProduct(id, controller.signal)
      .then((product) => {
        if (controller.signal.aborted) return;
        setState(product ? { status: "ready", product } : { status: "missing" });
      })
      .catch((err: unknown) => {
        if (controller.signal.aborted) return;
        setState({ status: "error", error: err instanceof Error ? err.message : String(err) });
      });
    return () => controller.abort();
  }, [id, attempt]);

  function retry() {
    setState({ status: "loading" });
    setAttempt((n) => n + 1);
  }

  return { state, retry };
}
