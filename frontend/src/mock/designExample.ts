// The example of core/service/design.go, for the demo.
import logo from "../../../core/service/example/papierleicht.png?inline";
import type {
  Company,
  InvoiceDraft,
  InvoiceLine,
} from "../../bindings/papierleicht.de/core/model/models";
import { documentHTML } from "./document";

const exampleIBAN = "DE02120300000000202051";

export function designExample(company: Company, own: boolean, template: InvoiceDraft): string {
  const issuer: Company = own
    ? {
        ...company,
        name: company.name || "Dein Unternehmen",
        iban: company.iban || exampleIBAN,
        address: {
          ...company.address,
          street: company.address.street || "Musterstraße 1",
          postcode: company.address.postcode || "12345",
          city: company.address.city || "Musterstadt",
          country: company.address.country || "DE",
        },
      }
    : {
        ...company,
        name: "papierleicht",
        contactName: "",
        email: "kontakt@papierleicht.de",
        phone: "",
        vatId: "",
        taxNumber: "12/345/67890",
        iban: exampleIBAN,
        bic: "",
        bankName: "Musterbank",
        additionalAccounts: [],
        smallBusiness: true,
        paymentMeansCode: "58",
        address: {
          street: "Musterstraße 1",
          additional: "",
          postcode: "12345",
          city: "Musterstadt",
          country: "DE",
        },
        logo: logo.split(",")[1],
      };
  const tax = issuer.smallBusiness
    ? { taxRate: "0", taxCategory: "E" }
    : { taxRate: "19", taxCategory: "S" };
  const line = (name: string, description: string, quantity: string, unit: string, price: string) =>
    ({
      id: name,
      productId: "",
      name,
      description,
      quantity,
      unit,
      unitPrice: price,
      ...tax,
    }) as InvoiceLine;
  const draft: InvoiceDraft = {
    ...template,
    id: "",
    number: "MUSTER-0001",
    kind: "invoice",
    status: "draft",
    taxTreatment: issuer.smallBusiness ? "small-business" : "standard",
    taxExemptionReason: "",
    adjustments: [],
    buyerReference: "",
    precedingInvoiceNumber: "",
    periodStart: "",
    periodEnd: "",
    deliveryDate: template.issueDate,
    paymentReference: "",
    paymentMeansCode: issuer.paymentMeansCode,
    paymentTerms: "Zahlbar innerhalb von 14 Tagen ohne Abzug.",
    notes: "Beispielrechnung zur Ansicht, bitte nicht bezahlen.",
    customer: {
      ...template.customer,
      name: "Beispielkunde GmbH",
      contactName: "Erika Beispiel",
      email: "erika@beispielkunde.example",
      vatId: "",
      address: {
        street: "Beispielweg 5",
        additional: "",
        postcode: "54321",
        city: "Beispielstadt",
        country: "DE",
      },
    },
    lines: own
      ? [
          line("Beratung", "Vorbereitung, Termin und Zusammenfassung", "4", "HUR", "95.00"),
          line("Anfahrt", "", "1", "LS", "35.00"),
        ]
      : [
          line(
            "papierleicht Plus",
            "Jahresabo\nMehr Automatik und ein Änderungsprotokoll, dessen Stand täglich bestätigt wird",
            "1",
            "LS",
            "94.00",
          ),
        ],
  };
  return documentHTML(draft, issuer);
}
