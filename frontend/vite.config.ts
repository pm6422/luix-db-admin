import path from "path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

const BACKEND = "http://localhost:8030";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    port: 8031,
    strictPort: true,
    // The original Host header is kept, so the server accepts these requests as same-origin.
    proxy: {
      "/api": { target: BACKEND, changeOrigin: false },
      "/open-api": { target: BACKEND, changeOrigin: false },
    },
  },
});
