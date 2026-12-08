import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// The browser calls /api/... on the Vite server, which forwards to the Go API.
// One origin for the browser means the API needs no CORS headers.
const apiTarget = process.env.API_URL ?? "http://localhost:8080";

export default defineConfig({
  // Tailwind v4 finds the class names in the source itself: no config file, no PostCSS.
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      "/api": { target: apiTarget, rewrite: (path) => path.replace(/^\/api/, "") },
    },
  },
  test: { environment: "jsdom" },
});
