import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import { App } from "./App";
import { initPreferences } from "./shared/preferences";
import "@fontsource-variable/noto-sans-thai";
import "./styles.css";

initPreferences(); // before the first render; index.html already set the theme

// StrictMode runs every effect twice in development (mount, clean up, mount)
// to expose effects that forget to clean up.
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    {/* BrowserRouter is createWebHistory() */}
    <BrowserRouter>
      <App />
    </BrowserRouter>
  </StrictMode>,
);
