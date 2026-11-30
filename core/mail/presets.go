package mail

// Preset fills host, port and encryption for a common German or international
// provider. Values are the providers' published SMTP submission settings
// (checked 2026-11). Users can always change them.
type Preset struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"`
	// Hint says in one sentence what is special about this provider.
	Hint string `json:"hint"`
	// Steps lead to the password this provider expects. Empty when it is the
	// ordinary password of the mailbox.
	Steps []string `json:"steps,omitempty"`
	// PasswordLabel names that password the way the provider does.
	PasswordLabel string `json:"passwordLabel,omitempty"`
	// LinkURL opens the page the steps talk about.
	LinkURL   string `json:"linkUrl,omitempty"`
	LinkLabel string `json:"linkLabel,omitempty"`
	// Unsupported marks providers that refuse every sign-in by password.
	Unsupported bool `json:"unsupported,omitempty"`
}

var presets = []Preset{
	{ID: "gmail", Label: "Gmail / Google Workspace", Host: "smtp.gmail.com", Port: 587, Security: SecuritySTARTTLS,
		Hint: "Google lässt andere Programme nur mit einem eigenen App-Passwort zu. Dein normales Google-Passwort klappt hier nicht.",
		Steps: []string{
			"Schalte in deinem Google-Konto die Bestätigung in zwei Schritten ein, falls sie noch aus ist.",
			"Öffne bei Google die Seite „App-Passwörter“ und gib als Namen „papierleicht“ ein.",
			"Kopiere das Passwort, das Google dir zeigt, in das Feld unten.",
		},
		PasswordLabel: "App-Passwort von Google",
		LinkURL:       "https://myaccount.google.com/apppasswords", LinkLabel: "App-Passwörter bei Google öffnen"},
	{ID: "microsoft365", Label: "Microsoft 365 / Exchange Online", Host: "smtp.office365.com", Port: 587, Security: SecuritySTARTTLS,
		Hint: "Microsoft lässt die Anmeldung mit Passwort (SMTP AUTH) nur zu, wenn sie für dein Postfach freigeschaltet ist. Frag im Zweifel die Person, die euer Microsoft 365 verwaltet."},
	{ID: "outlook", Label: "Outlook.com / Hotmail", Host: "smtp-mail.outlook.com", Port: 587, Security: SecuritySTARTTLS, Unsupported: true,
		Hint: "Microsoft lässt bei privaten Outlook- und Hotmail-Adressen keine Anmeldung mit Passwort mehr zu. Nimm eine Adresse bei einem anderen Anbieter, oder verschicke deine Rechnungen selbst."},
	{ID: "icloud", Label: "iCloud", Host: "smtp.mail.me.com", Port: 587, Security: SecuritySTARTTLS,
		Hint: "Apple lässt andere Programme nur mit einem app-spezifischen Passwort zu. Dein normales Apple-Passwort klappt hier nicht.",
		Steps: []string{
			"Melde dich bei deinem Apple Account an und öffne „Anmeldung und Sicherheit“.",
			"Wähle „App-spezifische Passwörter“ und gib als Namen „papierleicht“ ein.",
			"Kopiere das Passwort, das Apple dir zeigt, in das Feld unten.",
		},
		PasswordLabel: "App-spezifisches Passwort",
		LinkURL:       "https://account.apple.com", LinkLabel: "Apple Account öffnen"},
	{ID: "ionos", Label: "IONOS", Host: "smtp.ionos.de", Port: 587, Security: SecuritySTARTTLS,
		Hint:          "Gemeint ist das Passwort deines Postfachs, nicht das deines IONOS-Kundenkontos.",
		PasswordLabel: "Passwort deines Postfachs"},
	{ID: "strato", Label: "Strato", Host: "smtp.strato.de", Port: 465, Security: SecurityTLS,
		Hint:          "Gemeint ist das Passwort deines Postfachs, nicht das deines Strato-Kundenkontos.",
		PasswordLabel: "Passwort deines Postfachs"},
	{ID: "gmx", Label: "GMX", Host: "mail.gmx.net", Port: 587, Security: SecuritySTARTTLS,
		Hint: "Bei GMX musst du den Zugriff für andere Programme einmal einschalten.",
		Steps: []string{
			"Melde dich im Browser bei GMX an und öffne in den E-Mail-Einstellungen „POP3/IMAP Abruf“.",
			"Setze den Haken bei „POP3 und IMAP Zugriff erlauben“ und speichere.",
			"Trage unten dein GMX-Passwort ein. Nutzt du bei GMX die Zwei-Faktor-Anmeldung, brauchst du ein anwendungsspezifisches Passwort.",
		},
		PasswordLabel: "GMX-Passwort",
		LinkURL:       "https://www.gmx.net", LinkLabel: "GMX öffnen"},
	{ID: "webde", Label: "web.de", Host: "smtp.web.de", Port: 587, Security: SecuritySTARTTLS,
		Hint: "Bei WEB.DE musst du den Zugriff für andere Programme einmal einschalten.",
		Steps: []string{
			"Melde dich im Browser bei WEB.DE an und öffne in den E-Mail-Einstellungen „POP3/IMAP Abruf“.",
			"Setze den Haken bei „POP3 und IMAP Zugriff erlauben“ und speichere.",
			"Trage unten dein WEB.DE-Passwort ein. Nutzt du bei WEB.DE die Zwei-Faktor-Anmeldung, brauchst du ein anwendungsspezifisches Passwort.",
		},
		PasswordLabel: "WEB.DE-Passwort",
		LinkURL:       "https://web.de", LinkLabel: "WEB.DE öffnen"},
	{ID: "telekom", Label: "T-Online / Telekom Mail", Host: "securesmtp.t-online.de", Port: 465, Security: SecurityTLS,
		Hint: "Die Telekom hat für andere Programme ein eigenes Passwort. Dein Telekom-Login-Passwort klappt hier nicht.",
		Steps: []string{
			"Öffne im Telekom-Kundencenter „Profil verwalten“, dann „Login-Daten“ und „Weitere Passwörter“.",
			"Lege dort das „Passwort für E-Mail-Programme“ fest.",
			"Trage genau dieses Passwort unten ein.",
		},
		PasswordLabel: "Passwort für E-Mail-Programme",
		LinkURL:       "https://www.telekom.de/hilfe/apps-dienste/e-mail/programme/passwort-verwalten", LinkLabel: "Anleitung der Telekom öffnen"},
}

// Presets returns a copy of the built-in provider presets.
func Presets() []Preset { return append([]Preset(nil), presets...) }
