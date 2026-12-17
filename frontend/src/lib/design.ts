import type { DocumentDesign } from "../../bindings/papierleicht.de/core/model/models";

/** The designs, and what sets each apart. */
export const layouts = [
  {
    id: "",
    label: "Klassisch",
    hint: "Linie unter dem Absender, Daten rechts neben dem Titel",
  },
  {
    id: "modern",
    label: "Modern",
    hint: "Farbige Tabelle, Daten im Kasten neben der Anschrift",
  },
  { id: "plain", label: "Schlicht", hint: "Ohne Farbe, viel Weißraum, Daten in einer Zeile" },
] as const;

/** Same colors as the renderer (core/pdfinvoice/colors.go). */
export const accents = [
  { id: "", label: "Grün", color: "#397e6b" },
  { id: "blue", label: "Blau", color: "#2f5f9e" },
  { id: "navy", label: "Marine", color: "#27446b" },
  { id: "bordeaux", label: "Bordeaux", color: "#8c2f3f" },
  { id: "plum", label: "Pflaume", color: "#6b4a7d" },
  { id: "copper", label: "Kupfer", color: "#96521f" },
  { id: "graphite", label: "Graphit", color: "#454c50" },
] as const;

/** The typefaces of the renderer (core/pdfinvoice/fonts.go). */
export const fonts = [
  { id: "", label: "Ohne Serifen" },
  { id: "serif", label: "Mit Serifen" },
] as const;

export const logoPositions = [
  { id: "left", label: "Links" },
  { id: "center", label: "Mitte" },
  { id: "", label: "Rechts" },
] as const;

/** Same values as the renderer (core/model, core/invoicelogo). */
export const minLogoScale = 30;
export const defaultLogoScale = 65;

/** The logo as printed, in mm, and its resolution there. */
export function printedLogo(design: DocumentDesign, pixels: { width: number; height: number }) {
  const scale = design.logoScale || defaultLogoScale;
  const percent = Math.min(100, Math.max(minLogoScale, scale)) / 100;
  const [boxWidth, boxHeight] = (design.hideSender ? [100, 30] : [70, 24]).map(
    (value) => value * percent,
  );
  let width = boxWidth,
    height = (boxWidth * pixels.height) / pixels.width;
  if (height > boxHeight) {
    height = boxHeight;
    width = (boxHeight * pixels.width) / pixels.height;
  }
  return { width, height, dpi: pixels.width / (width / 25.4) };
}

/** A design in a few words, e.g. for the summary of the setup. */
export function designSummary(design: DocumentDesign) {
  const layout = layouts.find((item) => item.id === (design.layout ?? "")) ?? layouts[0];
  const accent = accents.find((item) => item.id === (design.accent ?? "")) ?? accents[0];
  const font = fonts.find((item) => item.id && item.id === design.font);
  return [layout.label, layout.id === "plain" ? "" : accent.label, font?.label ?? ""]
    .filter(Boolean)
    .join(", ");
}
