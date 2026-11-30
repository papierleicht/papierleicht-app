import type {
  InvoiceDraft,
  InvoiceLine,
  Link,
} from "../../bindings/papierleicht.de/core/model/models";

/** One text for the record a link points to, as the core's Link.Key. */
export function linkKey(link: Link | null | undefined): string {
  return link?.kind && link.id ? `${link.kind}:${link.id}` : "";
}

/** Links of modules read "ext:<module>:<object>"; they stay with their invoice. */
export function isModuleLink(link: Link): boolean {
  return link.kind.startsWith("ext:");
}

const kindNames: Record<string, string> = {
  received: "Eingangsrechnung",
  expense: "Ausgabe",
};

/** How a link reads: its label, else the kind of record for the core's own kinds. */
export function linkText(link: Link): string {
  return link.label?.trim() || kindNames[link.kind] || "Verknüpfter Eintrag";
}

/**
 * The content of a copy keeps the core's links, a purchase source among them,
 * but not those of modules: they belong to the invoice they were made for.
 * Changes the copy it is given.
 */
export function withoutModuleLinks<D extends Pick<InvoiceDraft, "links" | "lines">>(copy: D): D {
  const core = (links: Link[] | null | undefined) =>
    (links ?? []).filter((link) => !isModuleLink(link));
  const links = core(copy.links);
  if (links.length) copy.links = links;
  else delete copy.links;
  if (copy.lines)
    copy.lines = copy.lines.map((line: InvoiceLine) => {
      const next = { ...line };
      const lineLinks = core(line.links);
      if (lineLinks.length) next.links = lineLinks;
      else delete next.links;
      if (next.purchaseLink && isModuleLink(next.purchaseLink)) delete next.purchaseLink;
      return next;
    });
  return copy;
}
