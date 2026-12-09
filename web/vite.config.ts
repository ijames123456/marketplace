import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// The browser calls /api/... on the Vite server, which forwards to the Go API.
// One origin for the browser means the API needs no CORS headers.
const apiTarget = process.env.API_URL ?? "http://localhost:8080";
// The assistant is a separate server (agent/), reached the same way.
const agentTarget = process.env.AGENT_URL ?? "http://127.0.0.1:8090";

export default defineConfig({
  // Tailwind v4 finds the class names in the source itself: no config file, no PostCSS.
  plugins: [react(), tailwindcss()],
  server: {
    // Do not add changeOrigin: true. It would rewrite Host to the API's address,
    // and Go's CSRF check compares Origin with Host in browsers that send no
    // Sec-Fetch-Site header: every login from them would get 403.
    proxy: {
      "/api": { target: apiTarget, rewrite: (path) => path.replace(/^\/api/, "") },
      // The agent checks Host too (DNS rebinding), and accepts localhost or 127.0.0.1.
      "/agent": { target: agentTarget, rewrite: (path) => path.replace(/^\/agent/, "") },
    },
  },
  test: { environment: "jsdom" },
});
