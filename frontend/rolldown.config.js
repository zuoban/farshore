import { fileURLToPath } from "node:url";
import { defineConfig } from "rolldown";

export default defineConfig({
  input: "app.js",
  platform: "browser",
  resolve: { alias: { "@": fileURLToPath(new URL(".", import.meta.url)) } },
  checks: { moduleLevelDirective: false },
  plugins: [{
    name: "sonner-static-css",
    transform: {
      filter: { id: /\/sonner\/dist\/index\.mjs$/ },
      handler(code) {
        return code.replace(/^__insertCSS\(.*\);$/m, "");
      },
    },
  }],
  transform: { define: { "process.env.NODE_ENV": JSON.stringify("production") } },
  watch: { watcher: { usePolling: true, pollInterval: 300 } },
  output: {
    file: "../web/dist/app.js",
    format: "iife",
    minify: true,
    comments: { legal: true },
  },
});
