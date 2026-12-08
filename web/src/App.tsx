import { useEffect, useState, type FormEvent } from "react";
import { ProductResults } from "./ProductResults";

export function App() {
  const [draft, setDraft] = useState(""); // what is typed
  const [q, setQ] = useState(""); // what was searched
  const [inStock, setInStock] = useState(false);

  // Debounce: every keystroke cancels the previous timer, so only a 300 ms pause searches.
  useEffect(() => {
    const timer = setTimeout(() => setQ(draft.trim()), 300);
    return () => clearTimeout(timer);
  }, [draft]);

  function submit(event: FormEvent) {
    event.preventDefault(); // Vue: @submit.prevent
    setQ(draft.trim());
  }

  return (
    <main>
      <h1>Marketplace</h1>
      <form onSubmit={submit}>
        {/* A controlled input is v-model written out by hand. */}
        <input
          aria-label="ค้นหาสินค้า"
          placeholder="ค้นหาสินค้า"
          maxLength={100}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
        />
        <button type="submit">ค้นหา</button>
        <label>
          <input type="checkbox" checked={inStock} onChange={(e) => setInStock(e.target.checked)} />
          เฉพาะที่มีของ
        </label>
      </form>
      {/* A new key throws the old component away, so items and cursor reset. */}
      <ProductResults key={JSON.stringify([q, inStock])} q={q} inStock={inStock} />
    </main>
  );
}
