import type { Company } from "../../bindings/papierleicht.de/core/model/models";
import { companyTaxTreatment, chooseCompanyTaxStatus } from "./tax.ts";

export type SetupStep =
  | "company"
  | "contact"
  | "tax"
  | "taxNumber"
  | "activity"
  | "vat"
  | "basis"
  | "payment"
  | "design"
  | "mail"
  | "start"
  | "plus"
  | "news"
  | "review";

/** The pages of the setup in their order, grouped into the parts of its progress. */
export const setupSteps: readonly { id: SetupStep; part: string }[] = [
  { id: "company", part: "Unternehmen" },
  { id: "contact", part: "Unternehmen" },
  { id: "tax", part: "Steuern" },
  { id: "taxNumber", part: "Steuern" },
  { id: "activity", part: "Steuern" },
  { id: "vat", part: "Steuern" },
  { id: "basis", part: "Steuern" },
  { id: "payment", part: "Rechnungen" },
  { id: "design", part: "Rechnungen" },
  { id: "mail", part: "Rechnungen" },
  { id: "start", part: "Extras" },
  { id: "plus", part: "Extras" },
  { id: "news", part: "Extras" },
  { id: "review", part: "Fertig" },
];

export const setupParts: readonly string[] = [...new Set(setupSteps.map((step) => step.part))];

/** The page before or after one, without the pages that do not concern this business. */
export function setupNeighbour(step: SetupStep, direction: 1 | -1, skip: SetupStep[]): SetupStep {
  let index = setupSteps.findIndex((item) => item.id === step) + direction;
  while (skip.includes(setupSteps[index]?.id)) index += direction;
  return setupSteps[index]?.id ?? step;
}

export const setupIndex = (step: SetupStep) => setupSteps.findIndex((item) => item.id === step);

/** Countries to choose from; a stored code outside the list stays selectable. */
export function setupCountries(current: string): { id: string; label: string }[] {
  const codes = ["DE", "AT", "CH", "BE", "BG", "CY", "CZ", "DK", "EE", "ES", "FI", "FR", "GB"];
  codes.push("GR", "HR", "HU", "IE", "IT", "LI", "LT", "LU", "LV", "MT", "NL", "NO", "PL", "PT");
  codes.push("RO", "SE", "SI", "SK", "TR", "US");
  const own = current.trim().toUpperCase();
  if (own && !codes.includes(own)) codes.push(own);
  const names = new Intl.DisplayNames("de", { type: "region", fallback: "code" });
  const label = (id: string) => (/^[A-Z]{2}$/.test(id) ? (names.of(id) ?? id) : id);
  const [first, ...rest] = codes.map((id) => ({ id, label: label(id) }));
  return [first, ...rest.sort((a, b) => a.label.localeCompare(b.label, "de"))];
}

/** The sender's electronic address in the invoice data is the contact e-mail
    until another kind of address is chosen in the settings. */
export function followContactEmail(company: Company) {
  if (company.endpointScheme && company.endpointScheme !== "EM") return;
  company.endpoint = company.email.trim();
  company.endpointScheme = company.endpoint ? "EM" : "";
}

export function setupMissing(company: Company): { step: SetupStep; message: string }[] {
  const missing: { step: SetupStep; message: string }[] = [];
  if (
    !company.name.trim() ||
    !company.address.street.trim() ||
    !company.address.city.trim() ||
    !company.address.postcode.trim()
  )
    missing.push({
      step: "company",
      message: "Trage deinen Unternehmensnamen und deine vollständige Anschrift ein.",
    });
  if (!/^[A-Z]{2}$/i.test(company.address.country.trim()))
    missing.push({
      step: "company",
      message: "Trage ein zweistelliges Länderkürzel ein, z. B. DE.",
    });
  if (!company.email.trim())
    missing.push({ step: "contact", message: "Trage deine Kontakt-E-Mail ein." });
  if (!company.vatId.trim() && !company.taxNumber.trim())
    missing.push({ step: "taxNumber", message: "Trage deine Steuernummer oder USt-IdNr. ein." });
  if (companyTaxTreatment(company) === "intra-community" && !company.vatId.trim())
    missing.push({
      step: "taxNumber",
      message: "Trage deine USt-IdNr. ein. Für innergemeinschaftliche Lieferungen brauchst du sie.",
    });
  if (["58", "30"].includes(company.paymentMeansCode || "58") && !company.iban.trim())
    missing.push({
      step: "payment",
      message: "Trage deine IBAN ein, damit Kunden per Überweisung zahlen können.",
    });
  return missing;
}

/** The tax profile asked during the setup; saved with the finance settings. */
export interface SetupTaxProfile {
  activity: string;
  filing: string;
  /** "" while not known; the tax area then asks once it needs the answer. */
  vatPeriod: string;
  taxBasis: string;
  vatExtension: boolean;
}

/** Answers that do not apply to this business are not stored. */
export function setupTaxAnswers(profile: SetupTaxProfile, company: Company): SetupTaxProfile {
  const vat = !company.smallBusiness && !company.taxStatusUnclear;
  const vatPeriod = vat && profile.vatPeriod !== "unknown" ? profile.vatPeriod : "";
  return {
    ...profile,
    vatPeriod,
    taxBasis: vat ? profile.taxBasis : "soll",
    vatExtension: ["monthly", "quarterly"].includes(vatPeriod) && profile.vatExtension,
  };
}

export function chooseSetupTax(company: Company, value: string) {
  chooseCompanyTaxStatus(company, value);
}
