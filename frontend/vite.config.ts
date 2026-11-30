import { defineConfig, mergeConfig, type UserConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import wails from "@wailsio/runtime/plugins/vite";
import { editionsConfig, editionsFromEnvironment } from "./vite.editions";

/** The app's build, with the editions in the given file or none. */
export function appConfig(editions: string | undefined): UserConfig {
  return mergeConfig(
    {
      server: {
        host: "127.0.0.1",
        port: Number(process.env.WAILS_VITE_PORT) || 9245,
        strictPort: true,
      },
      plugins: [svelte(), wails("./bindings")],
    },
    editionsConfig(editions),
  );
}

// https://vitejs.dev/config/
export default defineConfig(appConfig(editionsFromEnvironment()));
