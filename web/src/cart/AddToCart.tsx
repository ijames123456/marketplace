import { useRef, useState, type SubmitEvent } from "react";
import { Link, useLocation } from "react-router";
import { maxQuantity, setCartQuantity } from "../api/cart";
import type { Product } from "../api/products";
import { useAuth } from "../auth/AuthProvider";
import { useMessages } from "../shared/preferences";
import type { LoginState } from "../shared/routerState";
import { button, input, link } from "../shared/ui";
import { cartMessage } from "./cartMessage";

/**
 * The cart controls of the product page.
 * @param props.product - the product shown
 * @returns nothing when sold out or while auth is unknown, a login link, or the form
 */
export function AddToCart({ product }: Readonly<{ product: Product }>) {
  const t = useMessages();
  const { state } = useAuth();
  const { pathname } = useLocation();

  if (!product.in_stock) return null; // the stock badge already says why
  if (state.status === "anonymous") {
    return (
      <Link to="/login" state={{ from: pathname } satisfies LoginState} className={link}>
        {t.logInToAdd}
      </Link>
    );
  }
  if (state.status !== "user") return null;
  // Keyed by user: another user must not see this one's "added" message.
  return <QuantityForm key={state.user.id} product={product} />;
}

type Result = { ok: true; quantity: number } | { ok: false; error: unknown } | null;

/**
 * Sets how many of the product the cart holds.
 * @param props.product - an in-stock product
 * @returns the quantity select, the button and the outcome of the last send
 */
function QuantityForm({ product }: Readonly<{ product: Product }>) {
  const t = useMessages();
  const [quantity, setQuantity] = useState(1);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<Result>(null);
  const busy = useRef(false); // stops a double submit before the next render
  const choices = Array.from({ length: Math.min(product.stock, maxQuantity) }, (_, i) => i + 1);

  /**
   * Sends the chosen quantity.
   * @param event - the form submit, whose page reload is prevented
   * @returns resolves when the attempt is over; it never rejects
   */
  async function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy.current) return;
    busy.current = true;
    setPending(true);
    setResult(null);
    try {
      await setCartQuantity(product.id, quantity);
      setResult({ ok: true, quantity });
    } catch (err) {
      setResult({ ok: false, error: err });
    } finally {
      busy.current = false;
      setPending(false);
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-wrap items-center gap-3">
      <label className="flex items-center gap-2">
        {t.quantity}
        {/* Vue: v-model.number. React: value plus onChange. */}
        <select value={quantity} onChange={(e) => setQuantity(Number(e.target.value))} className={input}>
          {choices.map((n) => (
            <option key={n} value={n}>
              {n}
            </option>
          ))}
        </select>
      </label>
      {/* "Set", not "add": it replaces the quantity already in the cart. */}
      <button type="submit" disabled={pending} className={button}>
        {pending ? t.saving : t.setQuantity}
      </button>
      {result?.ok && (
        <output className="block rounded-lg bg-emerald-50 dark:bg-emerald-950 px-3 text-emerald-700 dark:text-emerald-300">
          {t.inCart(result.quantity)}{" "}
          <Link to="/cart" className={link}>
            {t.viewCart}
          </Link>
        </output>
      )}
      {result?.ok === false && (
        <p role="alert" className="text-red-700 dark:text-red-300">
          {cartMessage(result.error, t)}
        </p>
      )}
    </form>
  );
}
