<script lang="ts">
  import Term from "../../components/Term.svelte";
  import { fromApp } from "../../lib/fromApp";
  import { onMount, tick } from "svelte";
  import { Browser } from "@wailsio/runtime";
  import Icon from "../../components/Icon.svelte";
  import PapierleichtLogo from "../../components/PapierleichtLogo.svelte";
  import NewsletterSignup from "../../components/NewsletterSignup.svelte";
  import Notice from "../../components/Notice.svelte";
  import FormDialog from "../../components/FormDialog.svelte";
  import TrialOffer from "../../components/TrialOffer.svelte";
  import StatisticsChoices from "../../components/StatisticsChoices.svelte";
  import LifeBuoyIcon from "@lucide/svelte/icons/life-buoy";
  import CheckList from "../../components/CheckList.svelte";
  import DesignSettings from "./DesignSettings.svelte";
  import MailSetup from "./MailSetup.svelte";
  import SetupFromInvoice from "./SetupFromInvoice.svelte";
  import SetupPlusOffer from "./SetupPlusOffer.svelte";
  import SetupPayment from "./SetupPayment.svelte";
  import SetupMailPreview from "./SetupMailPreview.svelte";
  import { ValidateCompanyStep } from "../../../bindings/papierleicht.de/core/service/invoiceservice";
  import {
    Status as AccountStatus,
    TrialOffer as AccountTrialOffer,
  } from "../../../bindings/papierleicht.de/e-rechnung-studio/internal/app/accountservice";
  import type { Company } from "../../../bindings/papierleicht.de/core/model/models";
  import { serviceErrorMessage } from "../../lib/errors";
  import { migration as migrationAPI, type Source } from "../../lib/migration-api";
  import {
    chooseSetupTax,
    followContactEmail,
    setupCountries,
    setupIndex,
    setupMissing,
    setupNeighbour,
    setupParts,
    setupSteps,
    setupTaxAnswers,
    type SetupStep,
    type SetupTaxProfile,
  } from "../../lib/onboarding";
  import { designSummary } from "../../lib/design";
  import { takenLines, type TakenInvoice } from "../../lib/setupInvoice";
  import { setupPaymentGuidance } from "../../lib/setupGuidance";
  import {
    setupPlanSummary,
    setupShopSummary,
    setupSupportOffer,
    type SetupPlusTier,
  } from "../../lib/setupOffers";
  import { shopProviders, shopProviderByID } from "../../lib/shopProviders";
  import { setPlanStatus } from "../../lib/plan";
  import { trialLabel } from "../../lib/planStatus";
  import { trialLaterNote, validNewsletterEmail } from "../../lib/newsletter";
  let {
    company,
    busy,
    error = "",
    oncomplete,
    onrestore,
    onnote = () => {},
  }: {
    company: Company;
    busy: boolean;
    error?: string;
    /** shop is the provider to connect right after the start, if any;
        taxProfile goes into the tax profile under "Steuern";
        statistics is the choice „Bei der Verbesserung helfen“ of the last step. */
    oncomplete: (choices: {
      shop: string;
      migration: string;
      taxProfile: SetupTaxProfile;
      statistics: { improvement: boolean };
      /** An invoice written before, to archive and continue from. */
      invoice: TakenInvoice | null;
    }) => void;
    onrestore: () => void;
    /** A short note for the toast, e.g. where a put-off offer waits. */
    onnote?: (text: string) => void;
  } = $props();
  // One question per page; the pages are short enough to read without scrolling.
  const titles: Record<SetupStep, string> = {
    company: "Wie heißt dein Unternehmen?",
    contact: "Wie erreichen dich deine Kunden?",
    tax: "Bist du Kleinunternehmer?",
    taxNumber: "Wie lautet deine Steuernummer?",
    activity: "Was für eine Tätigkeit hast du?",
    vat: "Wie oft meldest du Umsatzsteuer?",
    basis: "Wann zählt die Umsatzsteuer?",
    payment: "Wie bezahlen dich deine Kunden?",
    design: "Wie sollen deine Rechnungen aussehen?",
    mail: "Rechnungen gleich aus der App mailen?",
    start: "Bringst du schon etwas mit?",
    plus: "Möchtest du mehr automatisieren?",
    news: "Neuigkeiten und Hilfe",
    review: "Stimmt alles?",
  };
  const vatChoices = [
    { id: "quarterly", title: "Alle drei Monate", hint: "Das gilt in der Regel." },
    {
      id: "monthly",
      title: "Jeden Monat",
      hint: "In der Regel ab mehr als 9.000 € Umsatzsteuer im Vorjahr.",
    },
    {
      id: "yearly",
      title: "Nur einmal im Jahr",
      hint: "Das Finanzamt hat dich von der Voranmeldung befreit.",
    },
    {
      id: "unknown",
      title: "Weiß ich noch nicht",
      hint: "Die App fragt später unter „Steuern“ noch einmal.",
    },
  ];
  let step = $state<SetupStep>("company");
  let furthest = $state(0);
  // Opened from the overview at the end: one change, then back there.
  let changing = $state(false);
  // svelte-ignore state_referenced_locally
  let addressExtra = $state(Boolean(company.address.additional));
  let taxConfirmed = $state(false);
  let taken = $state<TakenInvoice | null>(null);
  // How the business files its taxes; the same answers as the tax profile.
  // "unknown" is an answer, "" is none yet.
  let taxProfile = $state<SetupTaxProfile>({
    activity: "",
    filing: "self",
    vatPeriod: "",
    taxBasis: "soll",
    vatExtension: false,
  });
  // "" while unanswered.
  let mailChoice = $state<"" | "app" | "self">("");
  let mailAddress = $state("");
  let moves = $state(false);
  let moving = $state("");
  let sells = $state(false);
  let shop = $state("");
  let sources = $state<Source[]>([]);
  onMount(() => {
    migrationAPI.overview().then(
      (overview) => (sources = overview.sources),
      () => undefined,
    );
    // Asked early, so the page after the e-mail address does not wait for it.
    AccountTrialOffer().then(
      (offer) => (trialAvailable = offer.available),
      () => undefined,
    );
    // A free month that already runs, e.g. when the setup is done again.
    AccountStatus().then(
      (status) => {
        if (status?.trial) trialEnd = status.trialEnd;
      },
      () => undefined,
    );
  });
  // The free month of Plus for the newsletter: offered once, after the
  // e-mail address. trialEnd is set once it runs.
  let trialAvailable = $state(false);
  let trialAsked = $state(false);
  let trialOpen = $state(false);
  let trialBusy = $state(false);
  let trialEnd = $state("");
  let trialEmail = $state("");
  let trialPending = $state(false);
  // The dialog was closed while the code was on its way: the code and the
  // consent stay, and the last page asks for the code.
  let trialLater = $state(false);
  let trialAction = $state<{ label: string; disabled: boolean; run: () => void } | null>(null);
  function closeTrial() {
    if (trialBusy) return;
    if (trialPending) {
      trialLater = true;
      onnote("Den Code aus der E-Mail kannst du am Ende der Einrichtung eingeben.");
    } else if (trialAction) {
      // An offer still waiting for its button was put off, not answered.
      onnote(trialLaterNote);
    }
    trialOpen = false;
    trialPending = false;
    void submit();
  }
  let plusBooked = $state<"" | SetupPlusTier>("");
  let newsletterEmail = $state("");
  // Helping is off until chosen.
  let statistics = $state({ improvement: false });
  let localError = $state("");
  let checking = $state(false);
  let errorElement: HTMLDivElement | undefined = $state();
  let heading: HTMLHeadingElement;
  const locked = $derived(busy || checking);
  const index = $derived(setupIndex(step));
  const part = $derived(setupSteps[index].part);
  const tax = $derived(
    company.taxStatusUnclear ? "unknown" : company.smallBusiness ? "small-business" : "standard",
  );
  const payment = $derived(company.paymentMeansCode || "58");
  const transfer = $derived(["58", "30"].includes(payment));
  const missing = $derived(setupMissing(company));
  // Pages without a question for this business.
  const skipped = $derived<SetupStep[]>([
    ...(taxConfirmed && tax !== "standard" ? (["vat", "basis"] as const) : []),
    // Who opened the booking page gets the newsletter offer there.
    ...(plusBooked ? (["news"] as const) : []),
    // The free month is Plus and came with the newsletter.
    ...(trialEnd ? (["plus", "news"] as const) : []),
    // A free month waiting for its code brings the newsletter, too.
    ...(trialLater && !trialEnd ? (["news"] as const) : []),
  ]);
  const countries = $derived(setupCountries(company.address.country));
  const movingName = $derived(sources.find((source) => source.id === moving)?.name ?? moving);
  // Pages that can wait: the button says so and steps back visually.
  const later = $derived(
    (step === "mail" && mailChoice !== "self" && !mailAddress) ||
      (step === "taxNumber" && !company.taxNumber.trim() && !company.vatId.trim()) ||
      (step === "payment" && transfer && !company.iban.trim()),
  );
  const skips = $derived((step === "plus" && !plusBooked) || (step === "news" && !newsletterEmail));
  async function openSupport() {
    let manage = "https://papierleicht.de/konto";
    try {
      manage = (await AccountStatus())?.manageUrl || manage;
    } catch {
      // The default page works as well.
    }
    try {
      await Browser.OpenURL(fromApp(`${manage}?tarif=support`, "einrichtung"));
    } catch {
      localError = `Die Website ließ sich nicht öffnen. Du findest den Support unter ${manage}?tarif=support.`;
    }
  }
  async function go(next: SetupStep, fromReview = false) {
    changing = fromReview;
    step = next;
    localError = "";
    await tick();
    heading.focus({ preventScroll: true });
    window.scrollTo({ top: 0, behavior: "instant" });
  }
  async function fail(message: string) {
    localError = message;
    await tick();
    // The message is announced; the cursor stays in the field to correct.
    errorElement?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }
  /** The open question of a page that needs an answer, "" if there is none. */
  function unanswered(page: SetupStep): string {
    if (page === "tax" && !taxConfirmed)
      return "Wähle eine Antwort. „Weiß ich noch nicht“ ist auch in Ordnung.";
    if (page === "activity" && !taxProfile.activity)
      return "Wähle, ob du ein Gewerbe hast oder freiberuflich arbeitest.";
    if (page === "vat" && !skipped.includes("vat") && !taxProfile.vatPeriod)
      return "Wähle eine Antwort. „Weiß ich noch nicht“ ist auch in Ordnung.";
    if (page === "start" && moves && !moving) return "Wähle dein bisheriges Programm aus.";
    if (page === "start" && sells && !shop) return "Wähle deinen Online-Shop aus.";
    return "";
  }
  /** Checks entered numbers before the next page; opens the page they belong to. */
  async function numbersValid(pages: ("taxNumber" | "payment")[]): Promise<boolean> {
    checking = true;
    try {
      for (const page of pages) {
        const issues = await ValidateCompanyStep(
          JSON.parse(JSON.stringify(company)),
          page === "taxNumber" ? "tax" : "payment",
        );
        if (!issues?.length) continue;
        if (step !== page) await go(page, step === "review");
        await fail(issues.map((issue) => issue.message).join(" "));
        return false;
      }
      return true;
    } catch (e) {
      await fail(
        serviceErrorMessage(e, "Wir konnten deine Angaben nicht prüfen. Versuche es noch einmal."),
      );
      return false;
    } finally {
      checking = false;
    }
  }
  async function submit(target?: SetupStep) {
    if (locked) return;
    localError = "";
    const open = unanswered(step);
    if (open) return fail(open);
    if (step === "contact") {
      followContactEmail(company);
      if (trialAvailable && !trialAsked && !trialEnd && validNewsletterEmail(company.email)) {
        trialAsked = true;
        trialOpen = true;
        return;
      }
    }
    if (step === "taxNumber" || step === "payment") {
      if (!(await numbersValid([step]))) return;
    }
    if (step !== "review") {
      const next = target ?? (changing ? "review" : setupNeighbour(step, 1, skipped));
      furthest = Math.max(furthest, setupIndex(next));
      return go(next);
    }
    if (!(await numbersValid(["taxNumber", "payment"]))) return;
    const gap =
      missing.find((item) => item.step === "company")?.step ??
      setupSteps.find((item) => unanswered(item.id))?.id;
    if (gap) {
      await go(gap, true);
      const message = unanswered(gap);
      if (message) await fail(message);
      return;
    }
    company.paymentMeansCode = payment;
    oncomplete({
      shop: sells ? shop : "",
      migration: moves ? moving : "",
      taxProfile: setupTaxAnswers(taxProfile, company),
      statistics: { ...statistics },
      invoice: taken,
    });
  }
  /** Opens a part of the progress: back at any time, forward as far as reached. */
  function openPart(name: string) {
    const pages = setupSteps.filter((item) => item.part === name && !skipped.includes(item.id));
    const first = pages[0].id;
    if (setupIndex(first) > index) void submit(first);
    else void go(first);
  }
  const partReached = (name: string) =>
    setupSteps.findIndex((item) => item.part === name) <= furthest;
  /** How much of a part is done, for its bar in the progress. */
  function partProgress(name: string): number {
    const pages = setupSteps.filter((item) => item.part === name && !skipped.includes(item.id));
    const position = pages.findIndex((item) => item.id === step);
    if (position >= 0) return (position + 1) / pages.length;
    return setupParts.indexOf(name) < setupParts.indexOf(part) ? 1 : 0;
  }
  const taxChoices = [
    {
      id: "standard",
      title: "Nein",
      hint: "Auf deinen Rechnungen steht normalerweise Umsatzsteuer, meist 19 % oder 7 %.",
    },
    {
      id: "small-business",
      title: "Ja, ich nutze die Kleinunternehmerregelung",
      hint: "Deine Rechnungen sind ohne Umsatzsteuer. Den nötigen Hinweis setzt die App für dich.",
    },
    {
      id: "unknown",
      title: "Weiß ich noch nicht",
      hint: "Kein Problem. Du kannst alles vorbereiten und klärst es vor der ersten Rechnung.",
    },
  ];
  const review = $derived<{ step: SetupStep; label: string; lines: string[] }[]>([
    {
      step: "company",
      label: "Unternehmen",
      lines: [
        company.name,
        [
          company.address.street,
          company.address.additional,
          `${company.address.postcode} ${company.address.city}`,
        ]
          .filter((line) => line?.trim())
          .join(", "),
      ],
    },
    {
      step: "contact",
      label: "Kontakt",
      lines: [
        [company.email || "Keine E-Mail", company.phone, company.contactName]
          .filter((line) => line?.trim())
          .join(" · "),
      ],
    },
    {
      step: "tax",
      label: "Umsatzsteuer",
      lines: [
        tax === "unknown"
          ? "Noch offen, vor der ersten Rechnung klären"
          : tax === "small-business"
            ? "Kleinunternehmer"
            : "Kein Kleinunternehmer",
      ],
    },
    {
      step: "taxNumber",
      label: "Steuernummer",
      lines: [company.taxNumber, company.vatId].filter((line) => line.trim()).length
        ? [company.taxNumber, company.vatId].filter((line) => line.trim())
        : ["Noch offen"],
    },
    {
      step: "activity",
      label: "Tätigkeit",
      lines: [
        `${taxProfile.activity === "trade" ? "Gewerbe" : "Freiberuflich"} · Steuererklärungen ${taxProfile.filing === "advisor" ? "macht die Kanzlei" : "machst du selbst"}`,
      ],
    },
    ...(skipped.includes("vat")
      ? []
      : [
          {
            step: "vat" as const,
            label: "Voranmeldung",
            lines: [
              taxProfile.vatPeriod === "unknown"
                ? "Noch offen"
                : (vatChoices.find((choice) => choice.id === taxProfile.vatPeriod)?.title ??
                  "Noch offen"),
            ],
          },
          {
            step: "basis" as const,
            label: "Umsatzsteuer zählt",
            lines: [
              taxProfile.taxBasis === "ist"
                ? "Wenn der Kunde bezahlt hat (Ist)"
                : "Wenn du geleistet hast (Soll)",
            ],
          },
        ]),
    {
      step: "payment",
      label: "Bezahlung",
      lines: [
        setupPaymentGuidance[payment]?.title ?? "",
        ...(transfer
          ? [[company.iban || "IBAN noch offen", company.bankName].filter(Boolean).join(" · ")]
          : []),
      ],
    },
    {
      step: "design",
      label: "Design",
      lines: [`${designSummary(company.design)} · ${company.logo ? "mit Logo" : "ohne Logo"}`],
    },
    {
      step: "mail",
      label: "Versand",
      lines: [
        mailChoice === "self"
          ? "Du verschickst Rechnungen selbst"
          : mailAddress
            ? `Aus der App, von ${mailAddress}`
            : "Noch nicht eingerichtet",
      ],
    },
    ...(taken
      ? [{ step: "company" as const, label: "Deine Rechnung", lines: takenLines(taken) }]
      : []),
    {
      step: "start",
      label: "Mitgebracht",
      lines: [
        moves ? `Umzug aus ${movingName}` : "Kein Umzug",
        setupShopSummary(sells ? shop : "", (id) => shopProviderByID(id)?.label),
      ],
    },
    {
      step: "plus",
      label: "Tarif",
      lines: [
        setupPlanSummary(plusBooked, trialEnd ? trialLabel(trialEnd) : ""),
        ...(trialEnd && trialEmail && !plusBooked ? [`Newsletter an ${trialEmail}`] : []),
      ],
    },
    ...(plusBooked || trialEnd
      ? []
      : [
          {
            step: "news" as const,
            label: "Newsletter",
            lines: [
              newsletterEmail ? `Bestätigung an ${newsletterEmail} geschickt` : "Nicht abonniert",
            ],
          },
        ]),
  ]);
</script>

<main class="welcome-page setup-wizard" class:wide={step === "design"}>
  <div class="welcome-brand"><PapierleichtLogo /></div>
  <nav aria-label="Einrichtung">
    <ol class="wizard-progress">
      {#each setupParts as name}
        <li>
          <button
            type="button"
            aria-current={part === name ? "step" : undefined}
            disabled={locked || !partReached(name)}
            onclick={() => openPart(name)}
          >
            <span class="wizard-bar" aria-hidden="true">
              <span style:width={`${partProgress(name) * 100}%`}></span>
            </span>{name}
          </button>
        </li>
      {/each}
    </ol>
  </nav>
  <form
    class="setup-form"
    oninput={() => (localError = "")}
    onsubmit={(event) => {
      event.preventDefault();
      submit();
    }}
  >
    <fieldset disabled={locked}>
      <h1 bind:this={heading} tabindex="-1">{titles[step]}</h1>
      {#if step === "company"}
        <p class="wizard-lead">
          So stehst du als Absender auf deinen Rechnungen. Leg dir am besten deine Steuernummer und
          deine IBAN bereit. Was du nicht zur Hand hast, trägst du später nach.
        </p>
        <SetupFromInvoice
          {company}
          bind:taken
          ontaken={(invoice) => {
            if (invoice.taxStatus) taxConfirmed = true;
            addressExtra = Boolean(company.address.additional);
          }}
        />
        <div class="form-grid cols-2">
          <label class="full-width">
            Name oder Firma<input
              required
              bind:value={company.name}
              autocomplete="organization"
              placeholder="Erika Muster oder Muster GmbH"
            />
          </label>
          <p class="form-help full-width wizard-tight">
            Selbstständig ohne Gesellschaft? Dann dein Vor- und Nachname, gern mit Zusatz wie „Erika
            Muster Grafikdesign“.
          </p>
          <label class="full-width">
            Straße und Hausnummer<input
              required
              bind:value={company.address.street}
              autocomplete="address-line1"
            />
          </label>
          {#if addressExtra}<label class="full-width">
              Adresszusatz<input
                bind:value={company.address.additional}
                autocomplete="address-line2"
                placeholder="z. B. Hinterhaus oder c/o"
              />
            </label>{/if}
          <div class="full-width wizard-place">
            <label>
              Postleitzahl<input
                required
                bind:value={company.address.postcode}
                autocomplete="postal-code"
              />
            </label>
            <label>
              Ort<input required bind:value={company.address.city} autocomplete="address-level2" />
            </label>
            <label>
              Land<select required bind:value={company.address.country}>
                {#each countries as country}<option value={country.id}>
                    {country.label}
                  </option>{/each}
              </select>
            </label>
          </div>
        </div>
        {#if !addressExtra}<button type="button" class="text" onclick={() => (addressExtra = true)}>
            Adresszusatz hinzufügen
          </button>{/if}
      {:else if step === "contact"}
        <p class="wizard-lead">
          Steht auf deinen Rechnungen, damit Kunden bei Fragen antworten können.
        </p>
        <div class="form-grid cols-2">
          <label class="full-width">
            E-Mail<input
              type="email"
              bind:value={company.email}
              autocomplete="email"
              placeholder="info@deine-firma.de"
            />
          </label>
          <label>
            Telefon (optional)<input type="tel" bind:value={company.phone} autocomplete="tel" />
          </label>
          <label>
            Ansprechpartner (optional)<input bind:value={company.contactName} autocomplete="name" />
          </label>
        </div>
      {:else if step === "tax"}
        <p class="wizard-lead">
          <Term id="kleinunternehmer">Kleinunternehmer</Term> schreiben keine Umsatzsteuer auf ihre Rechnungen.
          Das legst du beim Finanzamt fest. Ein Kleingewerbe ist etwas anderes.
        </p>
        <div class="wizard-choices">
          {#each taxChoices as choice}
            <label class:selected={taxConfirmed && tax === choice.id}>
              <input
                type="radio"
                name="tax"
                checked={taxConfirmed && tax === choice.id}
                onchange={() => {
                  chooseSetupTax(company, choice.id);
                  taxConfirmed = true;
                }}
              />
              <span><strong>{choice.title}</strong><small>{choice.hint}</small></span>
            </label>
          {/each}
        </div>
        <details class="link-toggle wizard-help">
          <summary>So findest du es heraus</summary>
          <ul>
            <li>
              Du hast schon Rechnungen geschrieben? Steht dort „§ 19“ oder „Kleinunternehmer“, wähle
              „Ja“. Steht dort Umsatzsteuer, wähle „Nein“.
            </li>
            <li>
              Du hast gerade angefangen? Deine Angabe steht im <Term
                id="fragebogen-steuerliche-erfassung"
              >
                Fragebogen zur steuerlichen Erfassung
              </Term>, den du an das Finanzamt geschickt hast.
            </li>
            <li>
              Deine Leistungen sind aus einem anderen Grund <Term id="steuerbefreiung">
                steuerfrei
              </Term>, etwa als Arztpraxis? Dann wähle „Nein“. Die Befreiung stellst du auf der
              Rechnung ein.
            </li>
          </ul>
          <p>Im Zweifel hilft deine Steuerberatung. Die App ersetzt sie nicht.</p>
        </details>
      {:else if step === "taxNumber"}
        <p class="wizard-lead">Eine von beiden Nummern gehört in der Regel auf deine Rechnungen.</p>
        <div class="form-grid cols-2">
          <label>
            <Term id="steuernummer">Steuernummer</Term><input
              bind:value={company.taxNumber}
              placeholder="z. B. 12/345/67890"
            /><small class="form-help">
              Steht oben auf den Briefen deines Finanzamts. Nicht gemeint ist deine persönliche
              Steuer-ID mit elf Ziffern.
            </small>
          </label>
          <label>
            USt-IdNr., falls du eine hast<input
              bind:value={company.vatId}
              placeholder="z. B. DE123456789"
            /><small class="form-help">
              Beginnt mit „DE“ und kommt vom Bundeszentralamt für Steuern. Viele Unternehmen haben
              keine.
            </small>
          </label>
        </div>
      {:else if step === "activity"}
        <p class="wizard-lead">
          Danach zeigt dir die App unter „Steuern“ die passenden Formulare und Fristen.
        </p>
        <div class="wizard-choices wizard-pair">
          {#each [{ id: "trade", title: "Gewerbe", hint: "Mit Gewerbeanmeldung, etwa Handel, Handwerk, Online-Shop oder Agentur." }, { id: "freelance", title: "Freiberuflich", hint: "Ohne Gewerbeanmeldung, etwa Ärztinnen, Architekten, Journalistinnen oder Künstler." }] as choice}
            <label class:selected={taxProfile.activity === choice.id}>
              <input
                type="radio"
                name="activity"
                value={choice.id}
                bind:group={taxProfile.activity}
              />
              <span><strong>{choice.title}</strong><small>{choice.hint}</small></span>
            </label>
          {/each}
        </div>
        <h2 class="wizard-question">Wer macht deine Steuererklärungen?</h2>
        <div class="wizard-choices wizard-pair">
          {#each [{ id: "self", title: "Ich selbst", hint: "Über Mein ELSTER. Die App zeigt dir, welche Zahl in welche Zeile gehört." }, { id: "advisor", title: "Meine Steuerkanzlei", hint: "Du gibst ihr die Daten aus der App weiter." }] as choice}
            <label class:selected={taxProfile.filing === choice.id}>
              <input type="radio" name="filing" value={choice.id} bind:group={taxProfile.filing} />
              <span><strong>{choice.title}</strong><small>{choice.hint}</small></span>
            </label>
          {/each}
        </div>
      {:else if step === "vat"}
        <p class="wizard-lead">
          Gemeint ist die <Term id="umsatzsteuer-voranmeldung">Umsatzsteuer-Voranmeldung</Term>. Was
          für dich gilt, hat dir das Finanzamt geschrieben.
        </p>
        <div class="wizard-choices wizard-pair">
          {#each vatChoices as choice}
            <label class:selected={taxProfile.vatPeriod === choice.id}>
              <input
                type="radio"
                name="vatPeriod"
                value={choice.id}
                bind:group={taxProfile.vatPeriod}
              />
              <span><strong>{choice.title}</strong><small>{choice.hint}</small></span>
            </label>
          {/each}
        </div>
        {#if ["monthly", "quarterly"].includes(taxProfile.vatPeriod)}<label class="wizard-check">
            <input type="checkbox" bind:checked={taxProfile.vatExtension} /> Ich habe eine <Term
              id="dauerfristverlaengerung"
            >
              Dauerfristverlängerung
            </Term>, also einen Monat mehr Zeit
          </label>{/if}
      {:else if step === "basis"}
        <p class="wizard-lead">
          Beispiel: Du arbeitest im März, dein Kunde zahlt im Mai. Gehört die Umsatzsteuer in den
          März oder in den Mai?
        </p>
        <div class="wizard-choices">
          {#each [{ id: "soll", title: "In den März, wenn ich geleistet habe", hint: "Der Normalfall. Das Finanzamt nennt es Soll-Versteuerung." }, { id: "ist", title: "In den Mai, wenn der Kunde bezahlt hat", hint: "Nur wenn das Finanzamt es dir genehmigt hat. Das heißt Ist-Versteuerung." }] as choice}
            <label class:selected={taxProfile.taxBasis === choice.id}>
              <input
                type="radio"
                name="taxBasis"
                value={choice.id}
                bind:group={taxProfile.taxBasis}
              />
              <span><strong>{choice.title}</strong><small>{choice.hint}</small></span>
            </label>
          {/each}
        </div>
      {:else if step === "payment"}
        <p class="wizard-lead">
          Das steht dann auf neuen Rechnungen. Für einzelne Rechnungen kannst du es ändern.
        </p>
        <SetupPayment {company} error={localError} />
      {:else if step === "design"}
        <p class="wizard-lead">
          Das Beispiel zeigt jede Änderung sofort, genau so, wie sie in der PDF steht. Du kannst das
          Design später jederzeit ändern.
        </p>
        <DesignSettings bind:company disabled={locked} />
      {:else if step === "mail"}
        <p class="wizard-lead">
          Text und Rechnung sind dann schon drin, du musst nichts speichern oder anhängen. Vor dem
          Senden siehst du die E-Mail noch einmal.
        </p>
        <div class="wizard-choices wizard-pair">
          <label class:selected={mailChoice === "app"}>
            <input type="radio" name="mail" value="app" bind:group={mailChoice} />
            <span>
              <strong>Ja, mit meiner E-Mail-Adresse</strong><small>
                Kunden sehen dich als Absender und antworten dir direkt.
              </small>
            </span>
          </label>
          <label class:selected={mailChoice === "self"}>
            <input type="radio" name="mail" value="self" bind:group={mailChoice} />
            <span>
              <strong>Nein, ich verschicke sie selbst</strong><small>
                Die App speichert jede Rechnung als Datei, du hängst sie an deine E-Mail an.
              </small>
            </span>
          </label>
        </div>
        {#if mailChoice === "app"}
          <section
            class:wizard-card={!mailAddress}
            class="wizard-mail"
            aria-label="E-Mail-Konto verbinden"
          >
            <MailSetup
              email={company.email}
              name={company.name}
              {busy}
              onsaved={(address) => (mailAddress = address)}
            />
          </section>
        {:else if !mailChoice}
          <p class="form-help wizard-example">So kommt deine Rechnung beim Kunden an:</p>
          <SetupMailPreview from={company.email} name={company.name} />
        {/if}
      {:else if step === "start"}
        <p class="wizard-lead">
          Wähle, was auf dich zutrifft. Nichts davon? Dann geh einfach weiter.
        </p>
        <div class="wizard-choices">
          <label class:selected={moves}>
            <input type="checkbox" bind:checked={moves} />
            <span>
              <strong>Ich habe bisher ein anderes Rechnungsprogramm benutzt</strong><small>
                Nach der Einrichtung holst du Rechnungen, Kunden, Artikel und Belege herüber.
              </small>
            </span>
          </label>
          {#if moves}<label class="wizard-field">
              <span>Welches Programm?</span><select bind:value={moving}>
                <option value="">Bitte wählen</option>{#each sources as source (source.id)}<option
                    value={source.id}
                  >
                    {source.name}{source.deadline
                      ? ` – endet am ${source.deadline.split("-").reverse().join(".")}`
                      : ""}
                  </option>{/each}
              </select>
            </label>{/if}
          <label class:selected={sells}>
            <input type="checkbox" bind:checked={sells} />
            <span>
              <strong>Ich verkaufe über einen Online-Shop</strong><small>
                Aus neuen Bestellungen werden Rechnungsentwürfe, die du nur noch prüfst.
              </small>
            </span>
          </label>
          {#if sells}<label class="wizard-field">
              <span>Welcher Shop?</span><select bind:value={shop}>
                <option value="">Bitte wählen</option>{#each shopProviders as provider}<option
                    value={provider.id}
                  >
                    {provider.label}
                  </option>{/each}
              </select>
            </label>{/if}
        </div>
      {:else if step === "plus"}
        <p class="wizard-lead">
          papierleicht ist kostenlos und bleibt es. Mit Plus nimmt dir die App zusätzlich Arbeit ab
          und bestätigt täglich den Stand deines Änderungsprotokolls.
        </p>
        <SetupPlusOffer bind:booked={plusBooked} />
      {:else if step === "news"}
        <p class="wizard-lead">
          Zwei freiwillige Angebote. Den Newsletter findest du auch später unter Einstellungen →
          Allgemein.
        </p>
        <NewsletterSignup
          email={company.email}
          source="app-onboarding"
          onrequested={(note) => (newsletterEmail = note.email)}
        />
        {#if !plusBooked}<section class="support-offer" aria-labelledby="setup-support-title">
            <span class="support-icon" aria-hidden="true"><LifeBuoyIcon size={20} /></span>
            <div>
              <p class="support-eyebrow">Support für die Community-Version</p>
              <h2 id="setup-support-title">{setupSupportOffer.name}</h2>
              <p>{setupSupportOffer.lead}</p>
              <CheckList items={setupSupportOffer.items} />
              <button type="button" class="secondary" onclick={openSupport}>
                Community Support ansehen
              </button>
              <p class="form-help">
                Gebucht wird auf papierleicht.de. Steuerliche und rechtliche Fragen beantwortet der
                Support nicht.
              </p>
            </div>
          </section>{/if}
      {:else}
        <p class="wizard-lead">
          Alles, was du hier festlegst, kannst du jederzeit unter „Einstellungen“ ändern.
        </p>
        {#if missing.length}<div class="wizard-missing">
            <Notice tone="info" title="Das kannst du später nachtragen">
              <ul>
                {#each missing as item}<li>
                    <button type="button" class="text" onclick={() => go(item.step, true)}>
                      {item.message}
                    </button>
                  </li>{/each}
              </ul>
            </Notice>
          </div>{/if}
        {#if trialLater && !plusBooked}<section
            class="setup-statistics setup-trial"
            aria-labelledby="setup-trial-title"
          >
            <h2 id="setup-trial-title">Plus 30 Tage mitnehmen</h2>
            <TrialOffer
              email={company.email}
              source="app-onboarding"
              agreed
              bind:busy={trialBusy}
              onstatus={(status) => {
                setPlanStatus(status);
                trialEmail = status.email;
              }}
              onoutcome={(outcome, periodEnd) => {
                if (outcome === "started") trialEnd = periodEnd;
              }}
            />
          </section>{/if}
        <dl class="wizard-review">
          {#each review as row}
            <div>
              <dt>{row.label}</dt>
              <dd>
                {#each row.lines as line}<span>{line}</span>{/each}
              </dd>
              <button
                type="button"
                class="text"
                aria-label={`${row.label} ändern`}
                onclick={() => go(row.step, true)}
              >
                Ändern
              </button>
            </div>
          {/each}
        </dl>
        <section class="setup-statistics" aria-labelledby="setup-statistics-title">
          <h2 id="setup-statistics-title">Hilfst du uns, die App zu verbessern?</h2>
          <p class="form-help">
            Freiwillig und jederzeit unter Einstellungen → Allgemein änderbar.
          </p>
          <StatisticsChoices bind:improvement={statistics.improvement} />
        </section>
      {/if}
      {#if (localError && step !== "payment") || error}<div class="wizard-error">
          <div bind:this={errorElement}>
            <Notice tone="error" role="alert">
              <p>{(step !== "payment" && localError) || error}</p>
            </Notice>
          </div>
        </div>{/if}
      <footer class="wizard-footer">
        {#if step !== "company"}<button
            type="button"
            class="secondary"
            data-back
            onclick={() => go(changing ? "review" : setupNeighbour(step, -1, skipped))}
          >
            Zurück
          </button>{/if}
        {#if step === "review"}<span>Bleibt auf diesem Gerät gespeichert</span>{/if}
        <button
          type="submit"
          class={(later || skips) && !changing ? "secondary" : "primary"}
          disabled={locked}
          formnovalidate={step === "mail" || step === "news"}
        >
          {checking
            ? "Wird geprüft …"
            : busy
              ? "Wird gespeichert …"
              : step === "review"
                ? "Fertig, los geht’s"
                : changing
                  ? "Zur Übersicht"
                  : later
                    ? "Später nachholen"
                    : skips
                      ? "Überspringen"
                      : "Weiter"}<Icon name="next" size={16} />
        </button>
      </footer>
    </fieldset>
  </form>
  {#snippet trialDone()}
    <button type="button" class="primary" onclick={closeTrial}>Weiter</button>
  {/snippet}
  {#if trialOpen}
    <!-- The offer brings its one button; the cross puts it off. -->
    <FormDialog
      title="Plus einen Monat gratis ausprobieren"
      busy={trialBusy}
      onclose={closeTrial}
      footer={trialAction ? undefined : trialDone}
      onsubmit={() => {
        if (trialAction && !trialAction.disabled) trialAction.run();
      }}
    >
      <TrialOffer
        email={company.email}
        source="app-onboarding"
        bind:busy={trialBusy}
        bind:action={trialAction}
        onpending={(pending) => (trialPending = pending)}
        onstatus={(status) => {
          setPlanStatus(status);
          trialEmail = status.email;
        }}
        onoutcome={(outcome, periodEnd) => {
          if (outcome === "started") trialEnd = periodEnd;
        }}
      />
    </FormDialog>
  {/if}
  {#if step === "company"}<p class="restore-link">
      Schon eingerichtet? <button type="button" class="text" onclick={onrestore} disabled={busy}>
        Lokale Sicherung wiederherstellen
      </button>
    </p>{/if}
</main>

<style>
  .setup-wizard {
    max-width: 760px;
    padding-top: 22px;
  }
  .setup-wizard.wide {
    max-width: 1080px;
  }
  .setup-wizard .welcome-brand {
    margin-bottom: 18px;
  }
  .wizard-progress {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 8px;
    margin: 0 0 18px;
    padding: 0;
    list-style: none;
  }
  .wizard-progress button {
    display: grid;
    gap: 8px;
    width: 100%;
    padding: 4px 0;
    border: 0;
    background: transparent;
    color: var(--theme-muted);
    font-size: 12px;
    text-align: left;
    overflow-wrap: anywhere;
  }
  .wizard-progress button[aria-current] {
    color: var(--theme-text);
    font-weight: 700;
  }
  .wizard-bar {
    display: block;
    height: 4px;
    overflow: hidden;
    border-radius: 2px;
    background: var(--theme-border);
  }
  .wizard-bar > span {
    display: block;
    height: 100%;
    border-radius: 2px;
    background: var(--theme-accent);
    transition: width 160ms ease;
  }
  h1 {
    margin: 0 0 10px;
    font-size: 28px;
  }
  h1:focus {
    outline: none;
  }
  .wizard-lead {
    margin: 0 0 20px;
    color: var(--theme-muted);
    font-size: 15px;
    line-height: 1.5;
  }
  .wizard-tight {
    margin: -8px 0 0;
  }
  .wizard-place {
    display: grid;
    grid-template-columns: 8rem minmax(0, 1fr) minmax(0, 1fr);
    gap: 15px;
  }
  .wizard-place label {
    min-width: 0;
  }
  .setup-form label small.form-help {
    margin: 0;
    font-weight: 400;
  }
  .setup-form button.text {
    padding-inline: 0;
    font-size: 13px;
  }
  .wizard-choices {
    display: grid;
    gap: 10px;
  }
  .wizard-pair {
    grid-template-columns: repeat(auto-fit, minmax(min(16rem, 100%), 1fr));
  }
  /* A question inside a page, smaller than the page's own heading. */
  .wizard-question {
    margin: 28px 0 10px;
    font-size: var(--ui-subsection-title-size);
  }
  .wizard-choices > label:not(.wizard-field) {
    font-size: 14px;
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 14px 16px;
    border: 1px solid var(--theme-border);
    border-radius: 8px;
    background: var(--theme-surface);
    cursor: pointer;
  }
  .wizard-choices > label.selected:not(.wizard-field) {
    border-color: var(--theme-focus);
    background: var(--theme-selected);
  }
  .wizard-choices input,
  .wizard-check input {
    flex-shrink: 0;
    width: auto;
    min-height: 0;
    margin-top: 3px;
    accent-color: var(--theme-accent);
  }
  .wizard-choices label > span {
    display: grid;
    gap: 4px;
    min-width: 0;
  }
  .wizard-choices small {
    font-size: 13px;
    color: var(--theme-muted);
    font-weight: 400;
    line-height: 1.5;
  }
  .wizard-field {
    display: grid;
    gap: 6px;
    max-width: 24rem;
    margin: 2px 0 8px;
    font-size: 13px;
  }
  .wizard-field span {
    font-weight: 600;
  }
  .wizard-check {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    margin-top: 14px;
    font-size: 13px;
    font-weight: 400;
  }
  .wizard-help {
    margin-top: 18px;
    font-size: 13px;
    line-height: 1.5;
  }
  .wizard-help ul {
    display: grid;
    gap: 8px;
    margin: 12px 0;
    padding-left: 18px;
  }
  .wizard-help p {
    margin: 0;
    color: var(--theme-muted);
  }
  .wizard-example {
    margin: 20px 0 8px;
  }
  .wizard-mail {
    margin-top: 16px;
  }
  .wizard-card {
    padding: 20px;
    border: 1px solid var(--theme-border);
    border-radius: 10px;
    background: var(--theme-surface);
  }
  .setup-statistics {
    margin: 16px 0 0;
    padding: 20px 22px;
    border: 1px solid var(--theme-border);
    border-radius: 10px;
    background: var(--theme-surface);
  }
  .setup-statistics h2 {
    margin: 0;
    font-size: var(--ui-section-title-size);
  }
  /* Above the summary: the same card, with the room below it. */
  .setup-trial {
    margin: 0 0 16px;
  }
  .setup-trial h2 {
    margin-bottom: 8px;
  }
  .setup-statistics .form-help {
    margin: 4px 0 14px;
  }
  .support-offer {
    display: flex;
    gap: 12px;
    margin: 16px 0 0;
    padding: 20px 22px;
    border: 1px solid var(--theme-border);
    border-radius: 10px;
    background: var(--theme-surface);
  }
  .support-icon {
    display: inline-flex;
    flex-shrink: 0;
    align-items: center;
    justify-content: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: var(--theme-selected);
    color: var(--theme-accent);
  }
  .support-eyebrow {
    margin: 0 0 2px;
    color: var(--theme-muted);
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  .support-offer h2 {
    margin: 0 0 8px;
    font-size: var(--ui-section-title-size);
  }
  .support-offer p {
    margin: 0 0 10px;
  }
  .support-offer :global(.check-list) {
    margin: 0 0 14px;
  }
  .support-offer .form-help {
    margin: 10px 0 0;
  }
  .wizard-missing {
    margin-bottom: 16px;
  }
  .wizard-missing ul {
    display: grid;
    gap: 4px;
  }
  .wizard-missing button {
    padding: 0;
    text-align: left;
  }
  .wizard-review {
    display: grid;
    margin: 0;
    border: 1px solid var(--theme-border);
    border-radius: 10px;
    background: var(--theme-surface);
  }
  .wizard-review > div {
    display: grid;
    grid-template-columns: 8.5rem minmax(0, 1fr) auto;
    gap: 4px 16px;
    align-items: baseline;
    padding: 10px 16px;
    font-size: 13px;
    line-height: 1.5;
  }
  .wizard-review > div + div {
    border-top: 1px solid var(--theme-border);
  }
  .wizard-review dt {
    color: var(--theme-muted);
  }
  .wizard-review dd {
    display: grid;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .wizard-review button {
    padding: 0;
  }
  .wizard-error {
    margin-top: 16px;
  }
  .wizard-footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    margin-top: 24px;
    padding-top: 20px;
    border-top: 1px solid var(--theme-border);
  }
  .wizard-footer span {
    color: var(--theme-muted);
    font-size: 12px;
  }
  .wizard-footer button[type="submit"] {
    margin-left: auto;
  }
  @media (max-width: 650px) {
    .wizard-place {
      grid-template-columns: minmax(0, 1fr);
    }
    .wizard-review > div {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .wizard-review dd {
      grid-row: 2;
      grid-column: 1 / -1;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .wizard-bar > span {
      transition: none;
    }
  }
</style>
