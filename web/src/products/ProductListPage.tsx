import { useEffect, useEffectEvent, useState, type SubmitEvent } from "react";
import { useSearchParams } from "react-router";
import { ProductResults } from "./ProductResults";
import { useMessages } from "../shared/preferences";
import { button, focusRing, input, surface } from "../shared/ui";

/**
 * The / page: the search form and its results. The search lives in the URL.
 * @returns the form and a ProductResults for the current q and in_stock
 */
export function ProductListPage() {
  const t = useMessages();
  // The URL, not component state, owns the search: it survives Back, refresh and
  // sharing the link, while useState dies when this page unmounts.
  const [params, setParams] = useSearchParams();
  const q = params.get("q") ?? ""; // what was searched: the URL owns it
  const inStock = params.get("in_stock") === "true";
  // The draft stays local: half-typed text is not a search yet.
  const [draft, setDraft] = useState(q);

  // The URL can change without remounting this page (the header link), so the box
  // must follow it. Setting state during render is React's alternative to Vue's
  // watch(q): no frame ever shows the stale text.
  const [seenQ, setSeenQ] = useState(q);
  if (q !== seenQ) {
    setSeenQ(q);
    // Our own search lands here too: keep the draft, with the spaces being typed.
    setDraft((old) => (old.trim() === q ? old : q));
  }

  /**
   * Sets or removes one search parameter in the URL.
   * @param name - the parameter name
   * @param value - the new value; "" removes the parameter
   */
  function setParam(name: string, value: string) {
    // Unlike a useState updater, "old" here is not the newest value: it is the URL
    // of the render that created this setParams.
    setParams(
      (old) => withParam(old, name, value),
      { replace: true }, // typing must not fill the history
    );
  }

  // The timer must call the newest setParam. One captured when the timer started
  // would undo a checkbox ticked meanwhile. useEffectEvent always sees the last render.
  const searchDraft = useEffectEvent(() => setParam("q", draft.trim()));

  // Debounce: every keystroke cancels the previous timer, so only a 300 ms pause searches.
  useEffect(() => {
    const timer = setTimeout(() => searchDraft(), 300);
    return () => clearTimeout(timer);
  }, [draft]);

  /**
   * Searches right away instead of waiting for the debounce.
   * @param event - the form's submit event; its default page reload is cancelled
   */
  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault(); // Vue: @submit.prevent
    setParam("q", draft.trim());
  }

  return (
    <>
      <form onSubmit={submit} className={`${surface} mb-6 flex flex-wrap items-center gap-3 p-4`}>
        {/* A controlled input is v-model written out by hand. */}
        <input
          className={`${input} sm:w-auto sm:flex-1`}
          aria-label={t.searchProducts}
          placeholder={t.searchProducts}
          maxLength={100}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
        />
        <button type="submit" className={button}>
          {t.search}
        </button>
        <label className="flex min-h-10 items-center gap-2">
          <input
            className={`size-4 accent-indigo-600 ${focusRing}`}
            type="checkbox"
            checked={inStock}
            onChange={(e) => setParam("in_stock", e.target.checked ? "true" : "")}
          />
          <span>{t.inStockOnly}</span>
        </label>
      </form>
      {/* A new key throws the old component away, so items and cursor reset. */}
      <ProductResults key={JSON.stringify([q, inStock])} q={q} inStock={inStock} />
    </>
  );
}

/**
 * Copies URL search parameters with one parameter changed. The original is
 * not modified.
 * @param old - the current parameters
 * @param name - the parameter to change
 * @param value - the new value; "" removes the parameter
 * @returns a new URLSearchParams
 */
function withParam(old: URLSearchParams, name: string, value: string): URLSearchParams {
  const next = new URLSearchParams(old);
  if (value) next.set(name, value);
  else next.delete(name);
  return next;
}
