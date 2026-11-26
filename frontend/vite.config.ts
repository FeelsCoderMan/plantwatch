import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  // Lightning CSS resolves the named size limits (@custom-media in
  // src/styles/sizes.css) into plain media queries at build time.
  css: { transformer: "lightningcss", lightningcss: { drafts: { customMedia: true } } },
  resolve: { tsconfigPaths: true }, // "@/…" imports: defined once, in tsconfig.json
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/setup.ts"],
    env: { TZ: "UTC", VITE_GRAFANA_URL: "http://grafana.test" }, // times render deterministically; a known Grafana address
  },
});
