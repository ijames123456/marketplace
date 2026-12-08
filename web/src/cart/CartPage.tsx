import { Link } from "react-router";
import { maxQuantity, type CartLine } from "../api/cart";
import { useAuth } from "../auth/AuthProvider";
import { formatSatang } from "../shared/format";
import { useMessages } from "../shared/preferences";
import type { LoginState } from "../shared/routerState";
import { alertBox, link, Loading, LoadError, Notice, outlineButton, surface } from "../shared/ui";
import { useCart } from "./useCart";
import { cartMessage } from "./cartMessage";

/**
 * The /cart page. What it shows depends on who is logged in.
 * @returns the heading and the loading, logged-out, error or cart view
 */
export function CartPage() {
  const t = useMessages();
  return (
    <>
      <h2 className="mb-4 text-2xl/relaxed font-bold">{t.cartTitle}</h2>
      <CartForUser />
    </>
  );
}

/**
 * @returns the view that matches the auth state
 */
function CartForUser() {
  const t = useMessages();
  const { state, retry } = useAuth();
  switch (state.status) {
    case "loading":
      return <Loading />;
    case "error":
      return <LoadError error={t.cartAuthFailed} onRetry={retry} />;
    case "anonymous":
      return (
        <Notice>
          <Link to="/login" state={{ from: "/cart" } satisfies LoginState} className={link}>
            {t.logInToSeeCart}
          </Link>
        </Notice>
      );
    case "user":
      // The key throws the old cart away when another user logs in, so one
      // user's cart never flashes for the next.
      return <CartView key={state.user.id} />;
  }
}

/**
 * Loads and shows the cart of the logged-in user.
 * @returns a loading, error, empty or list view
 */
function CartView() {
  const t = useMessages();
  const { state, retry, pending, changeError, setQuantity, remove } = useCart();

  if (state.status === "loading") return <Loading />;
  if (state.status === "error") return <LoadError error={cartMessage(state.error, t)} onRetry={retry} />;

  const { items, total_satang } = state.cart;
  return (
    <>
      {changeError !== null && (
        <p role="alert" className={`${alertBox} mb-4`}>
          {cartMessage(changeError, t)}
        </p>
      )}
      {items.length === 0 ? (
        <Notice>
          <p>{t.cartEmpty}</p>
          <Link to="/" className={link}>
            {t.browseProducts}
          </Link>
        </Notice>
      ) : (
        <div className={`${surface} p-4`}>
          {/* role="list": Safari drops list semantics when the markers are styled away. */}
          <ul /* NOSONAR S6822: redundant role */
            role="list"
            className="divide-y divide-stone-200 dark:divide-stone-700"
          >
            {items.map((line) => (
              <CartRow
                key={line.product.id}
                line={line}
                disabled={pending}
                onQuantity={setQuantity}
                onRemove={remove}
              />
            ))}
          </ul>
          <p className="border-t border-stone-200 dark:border-stone-700 pt-4 text-right text-xl/relaxed font-bold tabular-nums">
            {t.total(formatSatang(total_satang))}
          </p>
        </div>
      )}
    </>
  );
}

interface RowProps {
  line: CartLine;
  /** True while any change is being sent. */
  disabled: boolean;
  onQuantity: (productId: string, quantity: number) => void;
  onRemove: (productId: string) => void;
}

/**
 * One line of the cart. Vue would emit events; React passes callbacks down.
 * @param props - the line, whether controls are disabled, and the two callbacks
 * @returns the list item
 */
function CartRow({ line, disabled, onQuantity, onRemove }: Readonly<RowProps>) {
  const t = useMessages();
  const { product: p, quantity } = line;
  const limit = Math.min(p.stock, maxQuantity);
  // When stock has fallen below the quantity, "−" jumps down to what is left:
  // asking for one less could still be too many and get 409.
  const lower = Math.min(quantity - 1, limit);

  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-3">
      <div>
        <Link to={`/products/${encodeURIComponent(p.id)}`} className={link}>
          {p.name}
        </Link>
        <p className="text-stone-600 dark:text-stone-400 tabular-nums">{t.perUnit(formatSatang(p.price_satang))}</p>
        {quantity > p.stock && (
          <p className="rounded-lg bg-amber-50 dark:bg-amber-950 px-2 text-amber-800 dark:text-amber-200">
            {p.stock === 0 ? t.soldOutNow : t.unitsLeft(p.stock)}
          </p>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          aria-label={t.decrease(p.name)}
          disabled={disabled || lower < 1}
          onClick={() => onQuantity(p.id, lower)}
          className={`${outlineButton} min-w-10`}
        >
          −
        </button>
        <span className="min-w-8 text-center tabular-nums">{quantity}</span>
        <button
          type="button"
          aria-label={t.increase(p.name)}
          disabled={disabled || quantity >= limit}
          onClick={() => onQuantity(p.id, quantity + 1)}
          className={`${outlineButton} min-w-10`}
        >
          +
        </button>
        <span className="min-w-24 text-right font-medium tabular-nums">{formatSatang(line.subtotal_satang)}</span>
        <button
          type="button"
          aria-label={t.removeNamed(p.name)}
          disabled={disabled}
          onClick={() => onRemove(p.id)}
          className={outlineButton}
        >
          {t.remove}
        </button>
      </div>
    </li>
  );
}
