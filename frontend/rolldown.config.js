import { defineConfig } from "rolldown";

export default defineConfig({
  input: "app.js",
  platform: "browser",
  transform: { define: { "process.env.NODE_ENV": JSON.stringify("production") } },
  watch: { watcher: { usePolling: true, pollInterval: 300 } },
  output: {
    file: "../web/dist/app.js",
    format: "iife",
    minify: true,
    comments: { legal: true },
  },
});
