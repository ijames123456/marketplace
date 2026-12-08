import { Link, useLocation } from "react-router";
import type { Product } from "../api/products";
import { loadMessage } from "../shared/errorMessage";
import { formatSatang } from "../shared/format";
import { useMessages } from "../shared/preferences";
import type { ProductState } from "../shared/routerState";
import { StockBadge } from "./StockBadge";
import { Loading, LoadError, Notice, outlineButton, surface } from "../shared/ui";
import { useProducts } from "./useProducts";

/**
 * Shows one search's results, with loading, error and "load more" states.
 * @param props.q - the search text (fixed for this component's life)
 * @param props.inStock - whether only products in stock are listed
 * @returns the results section
 */
export function ProductResults({ q, inStock }: Readonly<{ q: string; inStock: boolean }>) {
  const t = useMessages();
  const { items, status, error, hasMore, loadMore, retry } = useProducts(q, inStock);

  const { search } = useLocation(); // the detail page needs it to link back

  return (
    <section>
      {status === "ready" && items.length === 0 && (
        <Notice>
          <p>{t.noProducts}</p>
        </Notice>
      )}

      {/* role="list": Safari drops list semantics when the markers are styled away. */}
      <ul role="list" /* NOSONAR S6822: redundant role */ className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {items.map((p) => (
          // key must identify the item, not its position.
          <ProductCard key={p.id} product={p} search={search} />
        ))}
      </ul>

      {status === "loading" && <Loading />}
      {status === "error" && <LoadError error={loadMessage(error, t)} onRetry={retry} />}
      {status === "ready" && hasMore && (
        <button onClick={loadMore} className={`${outlineButton} mx-auto mt-6 block w-full sm:w-auto`}>
          {t.loadMore}
        </button>
      )}
    </section>
  );
}

/**
 * One product in the grid. The whole card is clickable.
 * @param props.product - the product to show
 * @param props.search - the list's query string, passed on so the detail page can link back
 * @returns a list item
 */
function ProductCard({ product: p, search }: Readonly<{ product: Product; search: string }>) {
  return (
    <li className={`${surface} relative flex flex-col gap-2 p-4 hover:shadow-md`}>
      <h2 className="font-semibold">
        {/* <Link> is <router-link>: it changes the URL without reloading the page. */}
        {/* The ::after box stretches the click area over the card; the link's name stays the product name. */}
        <Link
          to={`/products/${encodeURIComponent(p.id)}`}
          state={{ search } satisfies ProductState}
          className="after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-indigo-600 dark:focus-visible:after:outline-indigo-400"
        >
          {p.name}
        </Link>
      </h2>
      {/* {text} is escaped by React, like {{ }} in Vue. */}
      <p className="line-clamp-2 text-stone-600 dark:text-stone-400">{p.description}</p>
      <div className="mt-auto flex flex-wrap items-center justify-between gap-2">
        <strong className="text-lg tabular-nums">{formatSatang(p.price_satang)}</strong>
        <StockBadge product={p} />
      </div>
    </li>
  );
}
