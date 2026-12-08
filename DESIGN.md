# DESIGN

Visual rules for `web/`. Domain words come from [CONTEXT.md](CONTEXT.md).

**Status: implemented in `web/`.** `npm test` and `npm run build` pass. List, detail and not-found pages were screenshotted in headless Chromium at 375px and 1280px. The register page (375px) and the logged-in header (1280px) were screenshotted in headless Chrome. The cart page was screenshotted at 375px and 1280px in headless Chrome. Not checked: screen reader, Safari, forced colors, a full keyboard pass.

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
| Input | `stone-500` border and placeholder |
| Success notice | `emerald-700` on `emerald-50` |
| Warning notice | `amber-800` on `amber-50` |

Use one accent color. Every text pair must meet WCAG AA contrast, and input borders 3:1. Light theme only.

## Typography
- Font: Noto Sans Thai Variable, self-hosted via `@fontsource-variable/noto-sans-thai`; fallback `system-ui, sans-serif`.
- Body uses `leading-relaxed`. Do not use `leading-tight`: Thai vowels and tone marks stack above and below the line.
- A large size sets its own tight line height; write `text-2xl/relaxed` where Thai text can appear.
- Prices use `tabular-nums`.

## Layout
- Mobile first; breakpoints `sm` and `lg` only.
- Full-width header holding the "Marketplace" `h1`, which links to `/`, and the user menu on the right. It wraps on narrow screens.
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
| Register and log in | One centered card (`max-w-md`). Field errors under their input; other errors above the form. Above the form: a green notice after registering, or an amber warning when the login state cannot be checked. Button disabled while sending |
| Cart | One card: lines with −/+, subtotal and an outlined remove button; total at the bottom. All controls disabled while a change is sent. Amber warning when quantity exceeds stock |
| Add to cart | On product detail: quantity select and primary button; green notice on success. Hidden when out of stock; a login link when logged out |
| User menu | Links when logged out; cart link, email and outlined log-out button when logged in |

## Shared components (`web/src/shared/ui.tsx`)
- `LoadError`: error message and retry button.
- `Notice`: empty and not-found box.
- `Loading`: status text with spinner.
- Class strings: `focusRing`, `container`, `surface`, `link`, `button`, `outlineButton`, `input`, `alertBox`.

`StockBadge` (`web/src/products/StockBadge.tsx`): stock state, always with text.

## Accessibility
- Buttons and links show a `focus-visible` outline in the accent color.
- Touch targets are at least 40px high.
- Animations respect `motion-reduce`.
- Never signal meaning by color alone.
- Give a list styled with no markers `role="list"`, so Safari keeps list semantics.
- Decorative icons and arrows are `aria-hidden`.
