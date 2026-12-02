import type { Company, Customer } from "../../bindings/papierleicht.de/core/model/models";
import type { SetupInvoice } from "../../bindings/papierleicht.de/core/service/models";

/** The invoice the setup takes over, with what comes along besides the sender. */
export interface TakenInvoice {
  path: string;
  invoice: SetupInvoice;
  customer: boolean;
  number: boolean;
}

type TextField =
  | "name"
  | "contactName"
  | "email"
  | "phone"
  | "vatId"
  | "taxNumber"
  | "iban"
  | "bic"
  | "bankName"
  | "paymentMeansCode";
const fields: TextField[] = [
  "name",
  "contactName",
  "email",
  "phone",
  "vatId",
  "taxNumber",
  "iban",
  "bic",
  "bankName",
  "paymentMeansCode",
];
/** The payments the setup offers; others are chosen on a single invoice. */
const offered = ["58", "30", "10", "97"];

/** Fills in what the invoice says; what it does not say stays as entered. */
export function applySetupInvoice(company: Company, invoice: SetupInvoice) {
  for (const field of fields) {
    const value = invoice.company[field]?.trim();
    if (!value || (field === "paymentMeansCode" && !offered.includes(value))) continue;
    company[field] = value;
  }
  const address = invoice.company.address;
  if (address.street.trim()) company.address = { ...address, country: address.country || "DE" };
  if (invoice.taxStatus) {
    company.smallBusiness = invoice.taxStatus === "small-business";
    company.taxStatusUnclear = false;
  }
}

/** One line to recognise a party by. */
export function partyLine(party: Company | Customer): string {
  return [party.name, party.address.city].filter((part) => part?.trim()).join(", ");
}

/** What the overview at the end of the setup says about it. */
export function takenLines(taken: TakenInvoice): string[] {
  return [
    `${taken.invoice.number} kommt in den Altbestand`,
    ...(taken.customer ? [`Kunde ${taken.invoice.customer.name}`] : []),
    ...(taken.number && taken.invoice.next ? [`Weiter mit Nummer ${taken.invoice.next}`] : []),
  ];
}
