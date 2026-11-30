# papierleicht Shop-Schnittstelle, Version 1 (Entwurf)

Mit dieser Schnittstelle verbindet sich [papierleicht](https://papierleicht.de) mit
einem selbstgebauten Online-Shop: papierleicht holt Bestellungen ab, macht daraus
Rechnungsentwürfe und lädt die festgeschriebenen Rechnungen wieder in den Shop
hoch, damit der Shop sie seinen Kunden schicken kann. Der Shop meldet zurück, ob
und wann er das getan hat.

Der Shop stellt nur HTTP-Endpunkte bereit. papierleicht fragt an; der Shop ruft
papierleicht nie selbst auf. Das passt zu einer Desktop-App, die nur läuft, wenn
sie geöffnet ist, und aus dem Internet nicht erreichbar ist.

> **Stand:** Entwurf. In papierleicht heißt der Anbieter „Eigener Shop“
> (`core/shops/custom.go`).

Die Schlüsselwörter MUSS, DARF NICHT, SOLL und KANN sind wie in RFC 2119 gemeint.

## Überblick

| Methode | Pfad                                        | Recht             | Zweck                                                      |
| ------- | ------------------------------------------- | ----------------- | ---------------------------------------------------------- |
| `GET`   | `{basis}`                                   | eines von beiden  | Selbstauskunft: Version, Shop, Rechte des Schlüssels       |
| `GET`   | `{basis}/v1/orders`                         | `orders.read`     | Bestellungen, die sich seit einem Zeitpunkt geändert haben |
| `PUT`   | `{basis}/v1/orders/{id}/documents/{nummer}` | `documents.write` | Rechnung oder Gutschrift als PDF ablegen                   |

`{basis}` ist die Adresse, die man in papierleicht einträgt, z. B.
`https://mein-shop.example/api/papierleicht`. Sie MUSS mit `https://` beginnen
und den Standardport 443 verwenden; papierleicht hängt keinen Schrägstrich an
(die Selbstauskunft liegt also genau unter `{basis}`). Alle Pfade sind fest; der Shop DARF NICHT
über das Manifest oder Weiterleitungen auf andere Adressen verweisen, und
papierleicht folgt keinen Weiterleitungen.

## Anmeldung

Jede Anfrage trägt einen API-Schlüssel:

```http
Authorization: Bearer <schlüssel>
```

- Der Shop erzeugt den Schlüssel in seiner Verwaltung und zeigt ihn **einmal**
  an. Er MUSS mindestens 128 Bit Zufall enthalten und SOLL nur als Hash
  (z. B. SHA-256) gespeichert werden.
- Jeder Schlüssel hat Rechte: `orders.read` (Bestellungen lesen) und/oder
  `documents.write` (Dokumente hochladen). Ein Schlüssel ohne das nötige Recht
  bekommt `403`.
- Der Schlüssel DARF NICHT in der Adresse stehen (Logs, Verlauf).
- Der Shop SOLL Schlüssel einzeln widerrufen können und SOLL anzeigen, wann ein
  Schlüssel zuletzt benutzt wurde.
- Fehlt der Schlüssel oder ist er falsch: `401` mit
  `WWW-Authenticate: Bearer`. Der Shop SOLL fehlgeschlagene Versuche je
  Absender begrenzen (`429`).

Zusätzliche Absicherung (VPN wie Tailscale oder WireGuard, IP-Freigaben) ist
Sache des Shops. papierleicht läuft auf dem Rechner des Nutzers und hat keine
feste Absenderadresse.

## Datenformate

- JSON in UTF-8, `Content-Type: application/json`.
- **Beträge** als Dezimal-String mit Punkt, ohne Tausendertrennzeichen, z. B.
  `"12.30"`. Nie als Zahl, damit nichts gerundet wird.
- **Steuersätze** als Prozent-String, z. B. `"19"`, `"7"`, `"0"`.
- **Mengen** als Dezimal-String, z. B. `"1"` oder `"0.5"`.
- **Zeitpunkte** nach RFC 3339 in UTC, z. B. `"2026-11-24T09:15:00Z"`.
  **Daten** als `"YYYY-MM-DD"`.
- **Währung** nach ISO 4217 (`"EUR"`), **Land** nach ISO 3166-1 alpha-2 (`"DE"`).
- Texte DÜRFEN KEINE Steuerzeichen enthalten (außer Zeilenumbruch in
  `description`). Höchstlängen: Namen und Bezeichnungen 200, Straße und Ort 100,
  Postleitzahl 20, E-Mail 254, Beschreibung 1000 Zeichen.
- Unbekannte Felder MÜSSEN ignoriert werden. Innerhalb von `v1` kommen nur neue,
  optionale Felder hinzu.

## Fehler

Fehler kommen als `application/problem+json` (RFC 9457):

```json
{
  "type": "about:blank",
  "title": "Not Found",
  "status": 404,
  "detail": "Bestellung nicht gefunden."
}
```

`detail` ist für Menschen gedacht. papierleicht zeigt ihn nicht ungeprüft an und
wertet nur `status` aus.

| Status | Bedeutung                                                         |
| ------ | ----------------------------------------------------------------- |
| `400`  | Anfrage unlesbar (z. B. ungültiger Cursor)                        |
| `401`  | Schlüssel fehlt oder ist ungültig                                 |
| `403`  | Schlüssel hat das nötige Recht nicht                              |
| `404`  | Bestellung unbekannt oder für die Schnittstelle nicht freigegeben |
| `409`  | Dokument mit dieser Nummer gibt es schon mit anderem Inhalt       |
| `413`  | Datei zu groß                                                     |
| `422`  | Inhalt verletzt die Regeln dieses Dokuments                       |
| `429`  | zu viele Anfragen, `Retry-After` beachten                         |

## `GET {basis}` – Selbstauskunft

papierleicht ruft das beim Verbinden auf, um Adresse und Schlüssel zu prüfen und
zu erfahren, was der Shop kann.

```json
{
  "api": "papierleicht-shop",
  "versions": ["1"],
  "shop": { "name": "Mein Shop", "url": "https://mein-shop.example" },
  "capabilities": ["orders.read", "documents.write"],
  "limits": { "document_max_bytes": 5242880 }
}
```

`capabilities` nennt die Rechte **dieses Schlüssels**. Fehlt `documents.write`,
lädt papierleicht keine Dokumente hoch.

## `GET {basis}/v1/orders` – Bestellungen

| Parameter       | Pflicht | Bedeutung                                                                           |
| --------------- | ------- | ----------------------------------------------------------------------------------- |
| `updated_since` | ja      | RFC-3339-Zeitpunkt; Bestellungen mit `updated_at >= updated_since` (einschließlich) |
| `cursor`        | nein    | Wert von `next_cursor` der vorigen Seite                                            |
| `limit`         | nein    | 1–100, Standard 100                                                                 |

Sortiert nach `updated_at`, dann `id`, aufsteigend. Der Cursor ist für
papierleicht undurchsichtig; die Reihenfolge MUSS stabil sein, auch wenn sich
während des Abrufs Bestellungen ändern (eine geänderte Bestellung erscheint dann
beim nächsten Abruf erneut).

```json
{
  "orders": [{ "…": "siehe unten" }],
  "next_cursor": "MTczMjQ0MDkwMDAwMDpkOGU…"
}
```

`next_cursor` ist `null` auf der letzten Seite. papierleicht holt immer alle
Seiten und übernimmt bei einem Fehler nichts.

**Welche Bestellungen?** Der Shop SOLL nur Bestellungen liefern, für die eine
Rechnung entstehen soll oder entstanden ist (`ready_for_invoice` ist oder war
`true`), und danach jede weitere Änderung daran. Unbezahlte Bestellungen, die nie
fertig werden, braucht papierleicht nicht (Datensparsamkeit).

### Bestellung

```json
{
  "id": "d8e1c2f0-6b1e-4c3a-9a51-0e8f3b2a7c11",
  "number": "1042",
  "created_at": "2026-11-20T18:03:11Z",
  "updated_at": "2026-11-22T08:41:05Z",
  "status": "paid",
  "paid_at": "2026-11-22T08:41:05Z",
  "ready_for_invoice": true,
  "fulfilled_on": "2026-11-23",
  "currency": "EUR",
  "customer": {
    "id": "3f0c…",
    "email": "kim@example.org",
    "first_name": "Kim",
    "last_name": "Muster",
    "company": null,
    "address": {
      "street": "Lindenweg 4",
      "additional": null,
      "postcode": "12345",
      "city": "Musterstadt",
      "country": "DE"
    }
  },
  "lines": [
    {
      "id": "9b2…",
      "kind": "item",
      "name": "Notizbuch",
      "description": "A5, liniert",
      "sku": null,
      "quantity": "2",
      "net_total": "24.00",
      "tax_rate": "0",
      "tax_total": "0.00"
    },
    {
      "id": "shipping",
      "kind": "shipping",
      "name": "Versand: DHL Paket",
      "quantity": "1",
      "net_total": "4.90",
      "tax_rate": "0",
      "tax_total": "0.00"
    }
  ],
  "adjustments": [
    {
      "kind": "discount",
      "name": "Gutschein HERBST",
      "net_amount": "2.40",
      "tax_rate": "0"
    }
  ],
  "totals": { "gross": "26.50", "tax": "0.00" },
  "documents": [
    {
      "type": "invoice",
      "number": "RE-2026-0042",
      "issued_on": "2026-11-22",
      "sha256": "4c1f…",
      "sent_at": "2026-11-22T09:02:40Z"
    }
  ]
}
```

| Feld                | Bedeutung                                                                                                                                                                                                 |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`                | Stabile, eindeutige Kennung im Shop (in Pfaden verwendet). Höchstens 100 Zeichen aus `A-Z a-z 0-9 - _`                                                                                                    |
| `number`            | Bestellnummer, wie der Kunde sie kennt                                                                                                                                                                    |
| `status`            | `pending` (wartet auf Zahlung), `paid`, `shipped`, `completed`, `canceled`, `refunded`                                                                                                                    |
| `paid_at`           | Zahlungseingang, `null` wenn unbezahlt                                                                                                                                                                    |
| `ready_for_invoice` | Der Shop entscheidet, ab wann eine Rechnung entstehen soll (bei Zahlung, bei Versand …). papierleicht legt erst dann einen Entwurf an                                                                     |
| `fulfilled_on`      | Tag, an dem die Bestellung vollständig geliefert war (Versand, Abholung, Bereitstellung digitaler Artikel), in der Zeitzone des Shops; `null`, solange das aussteht. Wird zum Leistungsdatum der Rechnung |
| `customer.id`       | Kundenkonto im Shop, `null` bei Gastbestellungen                                                                                                                                                          |
| `customer.address`  | **Rechnungsadresse**                                                                                                                                                                                      |
| `lines[].kind`      | `item`, `shipping` oder `fee`                                                                                                                                                                             |
| `lines[].net_total` | Nettobetrag der Zeile (Menge × Einzelpreis, nach Zeilenrabatten)                                                                                                                                          |
| `lines[].tax_total` | Steuer der Zeile, vom Shop gerundet                                                                                                                                                                       |
| `adjustments[]`     | Rabatte (`discount`) und Zuschläge (`surcharge`) auf die ganze Bestellung, `net_amount` positiv, mit dem Steuersatz der Zeilen, auf die sie wirken                                                        |
| `totals.gross`      | Endbetrag. MUSS gleich Summe `net_total` + `tax_total` ± `adjustments` (mit deren Steuer) sein                                                                                                            |
| `totals.tax`        | Summe der Steuer                                                                                                                                                                                          |
| `documents[]`       | Schon hochgeladene Dokumente (Nummer und SHA-256 des PDF) und ihr Versand an den Kunden, siehe [Versand an den Kunden](#versand-an-den-kunden)                                                            |

**Kleinunternehmer (§ 19 UStG):** alle `tax_rate` sind `"0"` und alle
`tax_total` `"0.00"`. Ob das passt, entscheidet papierleicht anhand der
eigenen Unternehmenseinstellungen.

**Änderungen nach der Rechnung:** Statuswechsel wie `paid` → `shipped` sind
normal. Ändern sich Positionen, Beträge oder Rechnungsadresse, nachdem eine
Rechnung entstanden ist, markiert papierleicht die Bestellung zur Prüfung
(Korrektur oder Gutschrift).

**Leistungsdatum:** Ein Bestelldatum ist kein Nachweis der Lieferung, deshalb
lässt papierleicht das Leistungsdatum leer, solange `fulfilled_on` fehlt oder
`null` ist. Sobald der Shop den Tag nennt, steht er im Rechnungsentwurf; kommt
er erst nach dem Entwurf (bezahlt, später versendet), trägt papierleicht ihn
nach, solange der Entwurf noch kein Leistungsdatum hat. Das gilt nicht als
Änderung der Bestellung, und festgeschriebene Rechnungen bleiben, wie sie sind.

## `PUT {basis}/v1/orders/{id}/documents/{nummer}` – Dokument ablegen

papierleicht ruft das auf, nachdem die Rechnung zu einer Bestellung
festgeschrieben ist. Gutschriften und Korrekturen lädt papierleicht noch nicht
hoch; `credit_note` und `corrects` sind dafür vorgesehen. `{nummer}` ist die Rechnungsnummer (1–64 Zeichen aus `A-Z a-z 0-9 . _ -`).

```http
PUT /api/papierleicht/v1/orders/d8e1…/documents/RE-2026-0042
Authorization: Bearer …
Content-Type: application/json
```

```json
{
  "type": "invoice",
  "issued_on": "2026-11-22",
  "currency": "EUR",
  "gross_total": "26.50",
  "corrects": null,
  "pdf": "JVBERi0xLjcK…",
  "xml": null
}
```

| Feld                      | Pflicht | Bedeutung                                                       |
| ------------------------- | ------- | --------------------------------------------------------------- |
| `type`                    | ja      | `invoice` oder `credit_note`                                    |
| `issued_on`               | ja      | Rechnungsdatum                                                  |
| `currency`, `gross_total` | ja      | Zur Kontrolle; Abweichungen vom Shop führen nicht zur Ablehnung |
| `corrects`                | nein    | Nummer des Dokuments, das eine Gutschrift korrigiert            |
| `pdf`                     | ja      | PDF (auch ZUGFeRD/Factur-X), Base64                             |
| `xml`                     | nein    | XRechnung/CII als XML, Base64                                   |

Regeln für den Shop:

- `{id}` MUSS eine Bestellung sein, die die Schnittstelle auch liefert, sonst `404`.
- Das PDF MUSS mit `%PDF-` beginnen, das XML mit `<?xml` oder `<`. Andere
  Inhalte: `422`. Größenlimit aus dem Manifest, sonst `413`.
- Der Shop DARF `{nummer}` und Dateinamen nie als Pfad verwenden, sondern legt
  die Datei unter einem selbst erzeugten Namen ab.
- Der Shop liefert die Dateien nie so aus, dass ein Browser sie als Seite
  darstellt (`Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`).
- **Wiederholbar:** Gibt es die Nummer an dieser Bestellung schon mit gleichem
  Inhalt (SHA-256 des PDF), antwortet der Shop `200`, sonst beim ersten Mal
  `201`. Gleiche Nummer mit anderem Inhalt: `409`, nichts wird ersetzt.
  Dokumente sind unveränderlich; eine Korrektur ist ein neues Dokument.

Antwort (`201` oder `200`):

```json
{
  "type": "invoice",
  "number": "RE-2026-0042",
  "sha256": "4c1f…",
  "created": true,
  "delivery": "shop",
  "sent_at": null
}
```

`delivery` und `sent_at` sagen, was mit dem Dokument weiter passiert, siehe
[Versand an den Kunden](#versand-an-den-kunden). papierleicht wiederholt fehlgeschlagene Uploads mit wachsendem Abstand
(ab 5 Minuten, höchstens 6 Stunden). Bei endgültigen Fehlern (`4xx` außer
`429`) zeigt papierleicht den Grund an der Bestellung an und versucht es erst
nach 6 Stunden oder beim nächsten Abruf von Hand erneut. Bittet der Shop
mit `Retry-After` um eine längere Pause, hält papierleicht sie ein, höchstens
6 Stunden. Steht die Nummer schon in `documents` der Bestellung, gilt die
Rechnung als übertragen, außer der Shop nennt dort eine andere SHA-256-Summe.

## Versand an den Kunden

„Übertragen“ heißt nur: Das Dokument liegt im Shop. Ob der Kunde es bekommen
hat, sagt der Shop getrennt davon, damit in papierleicht nie offen bleibt, wer
die Rechnung verschickt.

| Feld       | Wo                             | Bedeutung                                                                                                             |
| ---------- | ------------------------------ | --------------------------------------------------------------------------------------------------------------------- |
| `delivery` | Antwort auf `PUT`              | `"shop"`: der Shop schickt das Dokument selbst an den Kunden. `"manual"`: der Shop legt es nur ab, jemand muss senden |
| `sent_at`  | Antwort auf `PUT`, `documents` | Zeitpunkt, zu dem der Shop das Dokument zum ersten Mal an den Kunden geschickt hat; `null`, solange das aussteht      |

Regeln für den Shop:

- Ein Shop, der Dokumente an Kunden verschickt, MUSS `sent_at` in `documents`
  liefern und SOLL `delivery` in der Antwort auf `PUT` nennen. Ein Shop, der
  beide Felder weglässt, meldet den Versand nicht; papierleicht zeigt dann nur
  „übertragen“.
- `sent_at` DARF erst gesetzt werden, wenn der Versand geklappt hat (der
  Mailserver hat die Nachricht angenommen), und ändert sich danach nicht mehr.
- Hochladen und Versand sind Änderungen der Bestellung: Der Shop MUSS dabei
  `updated_at` der Bestellung erhöhen, damit papierleicht beides beim nächsten
  Abruf sieht.
- `delivery` ist eine Ankündigung für dieses Dokument, keine Zusage. Schlägt
  der Versand fehl, bleibt `sent_at` `null` und der Shop SOLL das in seiner
  Verwaltung zeigen.

papierleicht zeigt an der Bestellung, ob die Rechnung nur im Shop liegt oder
beim Kunden ist, und merkt sie mit dem ersten `sent_at` als verschickt vor,
damit sie niemand ein zweites Mal aus papierleicht sendet.

Ein Beispiel für `delivery`: Ein Shop schickt jede Rechnung an den Kunden, mit
seiner Mail zum Zahlungseingang oder als eigene Mail (`"shop"`), Rechnungen zu
stornierten Bestellungen aber nur von Hand (`"manual"`).

## Prüfliste für Shop-Entwickler

- [ ] Nur HTTPS, Schlüssel nur im `Authorization`-Header, gespeichert als Hash
- [ ] Rechte je Schlüssel, Widerruf, „zuletzt benutzt“
- [ ] `401`/`403`/`404` verraten nichts über fremde Bestellungen
- [ ] Beträge als Strings, Summen gehen auf den Cent auf
- [ ] Stabile Sortierung und Cursor, `updated_since` einschließlich
- [ ] Nur freigegebene Bestellungen, keine unnötigen personenbezogenen Daten
- [ ] Upload: Größe, Dateianfang, eigene Dateinamen, `409` statt Überschreiben
- [ ] Versand: `sent_at` erst nach geglücktem Versand, `updated_at` zieht mit
- [ ] Fehlversuche und Anfragen begrenzt
