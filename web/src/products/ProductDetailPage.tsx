import { Link, useLocation, useParams } from "react-router";
import type { Product } from "../api/products";
import { AddToCart } from "../cart/AddToCart";
import { loadMessage } from "../shared/errorMessage";
import { formatSatang } from "../shared/format";
import { useMessages } from "../shared/preferences";
import type { ProductState } from "../shared/routerState";
import { StockBadge } from "./StockBadge";
import { link, Loading, LoadError, Notice, surface } from "../shared/ui";
import { useProduct } from "./useProduct";

/**
 * The /products/:id page: a back link and the product's details.
 * @returns the page, keyed by the :id route parameter
 */
export function ProductDetailPage() {
  const t = useMessages();
  const { id = "" } = useParams(); // Vue: useRoute().params.id
  // The list puts its query string in the history state. Opening this URL directly
  // gives no state, so the link then goes to the unfiltered list.
  const passed: ProductState = useLocation().state ?? {};
  const search = passed.search ?? "";
  // React Router reuses the component when only :id changes, as Vue Router does.
  // The key forces a fresh one, so the previous product never flashes.
  return (
    <>
      <p className="mb-4">
        <Link to={{ pathname: "/", search }} className={link}>
          <span aria-hidden="true">← </span>
          {t.backToList}
        </Link>
      </p>
      <ProductDetail key={id} id={id} />
    </>
  );
}

/**
 * Loads and shows one product.
 * @param props.id - the product ID (fixed for this component's life)
 * @returns a loading, not-found, error or product view
 */
function ProductDetail({ id }: Readonly<{ id: string }>) {
  const t = useMessages();
  const { state, retry } = useProduct(id);

  switch (state.status) {
    case "loading":
      return <Loading />;
    case "missing":
      return (
        <Notice>
          <p>{t.productNotFound}</p>
        </Notice>
      );
    case "error":
      return <LoadError error={loadMessage(state.error, t)} onRetry={retry} />;
    case "ready":
      return <ProductArticle product={state.product} />;
  }
}

/**
 * The full view of a loaded product.
 * @param props.product - the product to show
 * @returns an article with name, price, stock and description
 */
function ProductArticle({ product: p }: Readonly<{ product: Product }>) {
  return (
    <article className={`${surface} flex flex-col items-start gap-3 p-6`}>
      {/* A size utility also sets a tight line height; "/relaxed" keeps room for Thai marks. */}
      <h2 className="text-2xl/relaxed font-bold">{p.name}</h2>
      <p className="text-3xl/relaxed font-bold text-indigo-600 dark:text-indigo-400 tabular-nums">
        {formatSatang(p.price_satang)}
      </p>
      <StockBadge product={p} />
      <AddToCart product={p} />
      <p className="whitespace-pre-line text-stone-600 dark:text-stone-400">{p.description}</p>
    </article>
  );
}
