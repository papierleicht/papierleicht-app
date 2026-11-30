import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { normalizePath, searchForWorkspaceRoot, type Plugin, type UserConfig } from "vite";

// Editions come in when the app is built: a file that exports them as default, named by the configuration or by the
// environment variable PAPIERLEICHT_EDITIONS (relative to the folder the
// command runs in). Without one the build has no edition. The editions import
// the app only through the alias @papierleicht/app.
//
// EXPERIMENTAL, like package shell.

const frontend = dirname(fileURLToPath(import.meta.url));

/** The editions file named by PAPIERLEICHT_EDITIONS, as an absolute path. */
export function editionsFromEnvironment(): string | undefined {
  const file = process.env.PAPIERLEICHT_EDITIONS?.trim();
  return file ? resolve(process.env.INIT_CWD || process.cwd(), file) : undefined;
}

const editionsID = "virtual:papierleicht/editions";
const mocksID = "virtual:papierleicht/edition-mocks";

/**
 * The modules src/main.ts and the demo's backend import. The app's own
 * import reads only the default export, so the mocks an editions file also
 * exports (named export "mocks") stay out of every build but the demo.
 */
function editionsModules(file: string | undefined): Plugin {
  const source = file && JSON.stringify(normalizePath(file));
  return {
    name: "papierleicht-editions",
    resolveId(id) {
      if (id === editionsID || id === mocksID) return "\0" + id;
    },
    load(id) {
      if (id === "\0" + editionsID)
        return source ? `export { default } from ${source};` : "export default [];";
      if (id === "\0" + mocksID)
        return source
          ? `import * as editions from ${source};\nexport default editions.mocks ?? {};`
          : "export default {};";
    },
  };
}

/** What a build needs to include the editions in file, or none. */
export function editionsConfig(file: string | undefined): UserConfig {
  return {
    plugins: [editionsModules(file)],
    resolve: {
      alias: { "@papierleicht/app": resolve(frontend, "src/editions/api.ts") },
      // Editions live outside frontend/ and have no node_modules of their own.
      dedupe: ["svelte", "@lucide/svelte", "@wailsio/runtime"],
    },
    server: file ? { fs: { allow: [searchForWorkspaceRoot(frontend), dirname(file)] } } : undefined,
  };
}
