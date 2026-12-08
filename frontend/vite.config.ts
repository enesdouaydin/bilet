import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  server: {
    host: true,
    watch: { usePolling: true }, // Windows + Docker: dosya degisikliklerini yakalamak icin
    proxy: { "/api": process.env.API_TARGET ?? "http://localhost:8000" },
  },
});