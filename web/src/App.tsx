import { Link, Route, Routes } from "react-router";
import { AuthProvider } from "./auth/AuthProvider";
import { LoginPage, RegisterPage } from "./auth/AuthPages";
import { CartPage } from "./cart/CartPage";
import { ChatPage } from "./chat/ChatPage";
import { ProductDetailPage } from "./products/ProductDetailPage";
import { ProductListPage } from "./products/ProductListPage";
import { container, focusRing, link, Notice } from "./shared/ui";
import { UserMenu } from "./auth/UserMenu";
import { PreferenceToggles } from "./shared/PreferenceToggles";
import { useMessages } from "./shared/preferences";

/**
 * The route table. The router itself is added outside (main.tsx or a test).
 * @returns the page layout with the route that matches the current URL, inside AuthProvider
 */
export function App() {
  return (
    // Everything that asks "who is logged in?" must be inside the provider.
    <AuthProvider>
      <Header />
      <main className={`${container} py-6`}>
        <Routes>
          <Route path="/" element={<ProductListPage />} />
          <Route path="/products/:id" element={<ProductDetailPage />} />
          <Route path="/cart" element={<CartPage />} />
          <Route path="/chat" element={<ChatPage />} />
          <Route path="/login" element={<LoginPage />} />
          <Route path="/register" element={<RegisterPage />} />
          <Route path="*" element={<UnknownPage />} />
        </Routes>
      </main>
    </AuthProvider>
  );
}

/**
 * The bar shown on every page.
 * @returns the header with the site name, which links to /, and the user menu
 */
function Header() {
  return (
    <header className="border-b border-stone-200 dark:border-stone-700 bg-white dark:bg-stone-900">
      <div className={`${container} flex flex-wrap items-center justify-between gap-x-4 py-3`}>
        <h1 className="text-xl font-bold">
          <Link to="/" className={`inline-block py-1.5 ${focusRing}`}>
            Marketplace
          </Link>
        </h1>
        <div className="flex flex-wrap items-center gap-3">
          <UserMenu />
          <PreferenceToggles />
        </div>
      </div>
    </header>
  );
}

/**
 * What any URL without a route shows.
 * @returns the message and a link to /
 */
function UnknownPage() {
  const t = useMessages();
  return (
    <Notice>
      <p>{t.pageNotFound}</p>
      <Link to="/" className={link}>
        {t.toProductList}
      </Link>
    </Notice>
  );
}
