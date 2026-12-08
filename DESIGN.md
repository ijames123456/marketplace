# DESIGN

Visual rules for `web/`. Domain words come from [CONTEXT.md](CONTEXT.md).

**Status: implemented in `web/`.** `npm test` and `npm run build` pass; the pages have not been checked visually yet.

## Stack
- Tailwind CSS v4 through `@tailwindcss/vite`; no `tailwind.config.js`, no PostCSS config.
- Theme tokens live in `@theme` in `web/src/styles.css`.
- No UI component library.

## Color

| Role | Utility |
|---|---|
| Page background | `stone-50` |
| Surface (header, card) | `white` with `stone-200` border |
| Text | `stone-900`; secondary `stone-600` |
| Accent (primary button, link, focus) | `indigo-600`; hover `indigo-700` |
| In stock badge | `emerald-700` on `emerald-50` |
| Out of stock badge | `stone-600` on `stone-100` |
| Error | `red-700` on `red-50`, border `red-200` |

Use one accent color. Every text pair must meet WCAG AA contrast. Light theme only.

## Typography
- Font: Noto Sans Thai Variable, self-hosted via `@fontsource-variable/noto-sans-thai`; fallback `system-ui, sans-serif`.
- Body uses `leading-relaxed`. Do not use `leading-tight`: Thai vowels and tone marks stack above and below the line.
- Prices use `tabular-nums`.

## Layout
- Mobile first; breakpoints `sm` and `lg` only.
- Full-width header holding the "Marketplace" `h1`, which links to `/`.
- Content container: `max-w-5xl mx-auto px-4`.

## Views

| View | Rules |
|---|---|
| Search | Card. Input on its own row on mobile; one row from `sm` |
| Product list | Grid of 1 / 2 / 3 columns. Whole card clickable through a stretched link. Description clamped to 2 lines |
| Load more | Secondary (outlined) button, centered; full width on mobile |
| Product detail | Back link, then one card: name, price, stock badge, description. No placeholder image |
| Loading | `role="status"` text with a decorative spinner |
| Empty and not found | Centered box with dashed border. The unknown-URL page also links to `/` |
| Error | `role="alert"` box with a retry button inside |

## Shared components (`web/src/ui.tsx`)
- `StockBadge`: stock state, always with text.
- `LoadError`: error message and retry button.
- `Notice`: empty and not-found box.

## Accessibility
- Buttons and links show a `focus-visible` outline in the accent color.
- Touch targets are at least 40px high.
- Animations respect `motion-reduce`.
- Never signal meaning by color alone.
- Give a list styled with no markers `role="list"`, so Safari keeps list semantics.
- Decorative icons and arrows are `aria-hidden`.
