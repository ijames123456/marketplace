// The cart of the logged-in user. Vue: a composable with ref() values.
import { useEffect, useRef, useState } from "react";
import { fetchCart, removeCartItem, setCartQuantity, type Cart } from "../api/cart";
import { unlessAborted } from "../shared/abortable";
import { cartMessage } from "./cartMessage";

type State = { status: "loading" } | { status: "ready"; cart: Cart } | { status: "error"; error: string };

/**
 * Loads the cart and changes it, one change at a time.
 *
 * Every change answers with the WHOLE cart. With two changes in flight, an older
 * answer arriving last would overwrite the newer one, so only one may run.
 * @returns state, retry(), pending, the last change error, setQuantity() and remove()
 */
export function useCart() {
  const [state, setState] = useState<State>({ status: "loading" });
  const [attempt, setAttempt] = useState(0); // changing it runs the effect again
  const [pending, setPending] = useState(false);
  const [changeError, setChangeError] = useState<string | null>(null);
  // pending reaches the screen only on the next render. A ref changes at once,
  // so a second click before that render is stopped too.
  const busy = useRef(false);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    fetchCart(signal)
      .then(unlessAborted(signal, (cart: Cart) => setState({ status: "ready", cart })))
      .catch(unlessAborted(signal, (err: unknown) => setState({ status: "error", error: cartMessage(err) })));
    return () => controller.abort();
  }, [attempt]);

  /** Goes back to loading and fetches the cart again. */
  function retry() {
    setState({ status: "loading" });
    setAttempt((n) => n + 1);
  }

  /**
   * Runs one change and shows its answer. Not aborted on unmount: aborting
   * cannot undo a request the server may already have done.
   * @param request - sends the change
   * @returns resolves when it is over; it never rejects
   */
  async function change(request: () => Promise<Cart>) {
    if (busy.current) return;
    busy.current = true;
    setPending(true);
    setChangeError(null);
    try {
      setState({ status: "ready", cart: await request() });
    } catch (err) {
      setChangeError(cartMessage(err));
    } finally {
      busy.current = false;
      setPending(false);
    }
  }

  return {
    state,
    retry,
    pending,
    changeError,
    setQuantity: (productId: string, quantity: number) => change(() => setCartQuantity(productId, quantity)),
    remove: (productId: string) => change(() => removeCartItem(productId)),
  };
}
