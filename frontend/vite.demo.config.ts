import { fileURLToPath } from "node:url";
import { defineConfig, mergeConfig, type Plugin, type UserConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { editionsConfig, editionsFromEnvironment } from "./vite.editions";

// Browser live demo for papierleicht.de: the Wails runtime is replaced by an
// in-memory backend (src/mock), so the build runs without the Go app. The
// build stays in frontend/dist-demo unless DEMO_OUT_DIR names another folder,
// as the website's own build does.

// The website embeds /demo-app/index.html.
const indexPage: Plugin = {
  name: "demo-index-page",
  enforce: "post",
  generateBundle(_, bundle) {
    const page = bundle["demo.html"];
    if (page) page.fileName = "index.html";
  },
};

/** The demo's build, with the editions in the given file or none. */
export function demoConfig(editions: string | undefined, outDir = "dist-demo"): UserConfig {
  return mergeConfig(
    {
      base: "/demo-app/",
      resolve: {
        alias: [
          {
            find: /^@wailsio\/runtime$/,
            replacement: fileURLToPath(new URL("./src/mock/runtime.ts", import.meta.url)),
          },
        ],
      },
      plugins: [svelte(), indexPage],
      build: {
        outDir: process.env.DEMO_OUT_DIR || outDir,
        emptyOutDir: true,
        rollupOptions: { input: fileURLToPath(new URL("./demo.html", import.meta.url)) },
      },
      server: { host: "127.0.0.1", port: 9246, strictPort: true, open: "/demo-app/demo.html" },
    },
    editionsConfig(editions),
  );
}

export default defineConfig(demoConfig(editionsFromEnvironment()));
