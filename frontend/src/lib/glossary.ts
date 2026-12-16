import glossary from "./glossary.json" with { type: "json" };

/**
 * The terms the app explains where they appear: a short explanation on hover,
 * focus or tap, and a link to the longer page in the lexicon on the website.
 * The website builds its lexicon pages for the same ids.
 */
export type GlossaryTerm = { id: string; term: string; short: string };

export const glossaryTerms: GlossaryTerm[] = glossary.terms;

const byId = new Map(glossaryTerms.map((t) => [t.id, t]));

export function glossaryTerm(id: string): GlossaryTerm | undefined {
  return byId.get(id);
}

/** The lexicon page of a term on papierleicht.de. */
export function lexiconUrl(id: string): string {
  return `${glossary.lexiconUrl}/${id}`;
}

/**
 * Where the hover sits next to the word, in window coordinates: below it if
 * there is room, otherwise above, and never past the window's edges.
 */
export function tipPosition(
  word: { left: number; top: number; bottom: number },
  tip: { width: number; height: number },
  view: { width: number; height: number },
  gap = 6,
  margin = 8,
): { left: number; top: number } {
  const left = Math.max(margin, Math.min(word.left, view.width - tip.width - margin));
  const below = word.bottom + gap;
  const top =
    below + tip.height + margin <= view.height || word.top - gap - tip.height < margin
      ? below
      : word.top - gap - tip.height;
  return { left, top };
}

const taxCaseTerms: Record<string, string> = {
  "small-business": "kleinunternehmer",
  "reverse-charge": "reverse-charge",
  "intra-community": "innergemeinschaftliche-lieferung",
  "zero-rated": "nullsteuersatz",
  export: "ausfuhrlieferung",
  exempt: "steuerbefreiung",
  "out-of-scope": "nicht-steuerbar",
  "margin-goods": "differenzbesteuerung",
  "margin-art": "differenzbesteuerung",
  "margin-collectibles": "differenzbesteuerung",
};

/** The glossary term behind a tax case of the invoice, if it has one. */
export function taxCaseTerm(treatment: string | undefined): string | undefined {
  return taxCaseTerms[treatment ?? ""];
}
