// Modules the build provides (vite.config.ts): the editions it includes and,
// for the browser demo, what answers in place of their modules. Without
// PAPIERLEICHT_EDITIONS both are empty.
declare module "virtual:papierleicht/editions" {
  const editions: readonly import("../lib/editions").EditionDefinition[];
  export default editions;
}

declare module "virtual:papierleicht/edition-mocks" {
  const mocks: import("../lib/editions").EditionMocks;
  export default mocks;
}
