package service

import (
	"encoding/base64"
	"strings"
	"testing"
)

func eml(parts ...string) string {
	body := "From: =?UTF-8?Q?B=C3=BCro_S=C3=BCd?= <rechnung@buero.example>\r\nTo: ich@example.org\r\nSubject: =?UTF-8?B?UmVjaG51bmcgw7xiZXIgTcO2YmVs?=\r\nDate: Fri, 27 Nov 2026 10:00:00 +0100\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"x\"\r\n\r\n"
	for _, p := range parts {
		body += "--x\r\n" + p + "\r\n"
	}
	return base64.StdEncoding.EncodeToString([]byte(body + "--x--\r\n"))
}

func attached(name, content string) string {
	return "Content-Type: application/octet-stream; name=\"" + name + "\"\r\nContent-Disposition: attachment; filename=\"" + name + "\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString([]byte(content))
}

func TestMailIsReadAndGivesItsInvoice(t *testing.T) {
	s := &InvoiceService{}
	text := "Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nAnbei die Rechnung f=C3=BCr den Tisch."
	m, err := s.ReadMail(eml(text, attached("R-1.pdf", "%PDF-1.4 x"), attached("agb.txt", "AGB")))
	if err != nil || m.Subject != "Rechnung über Möbel" || m.FromName != "Büro Süd" || m.FromAddress != "rechnung@buero.example" || m.Date != "2026-11-27" || !strings.Contains(m.Text, "für den Tisch") || len(m.Attachments) != 2 {
		t.Fatalf("%+v %v", m, err)
	}
	if !m.Attachments[0].Invoice || m.Attachments[1].Invoice {
		t.Fatalf("%+v", m.Attachments)
	}
	f, err := s.MailInvoice(eml(text, attached("R-1.pdf", "%PDF-1.4 x"), attached("agb.txt", "AGB")))
	if err != nil || f.Filename != "R-1.pdf" {
		t.Fatalf("%+v %v", f, err)
	}
	// The e-invoice wins over its picture; two pictures need a choice.
	if f, err = s.MailInvoice(eml(attached("R-1.pdf", "%PDF-1.4 x"), attached("../R-1.xml", "<Invoice/>"))); err != nil || f.Filename != "R-1.xml" {
		t.Fatalf("%+v %v", f, err)
	}
	if _, err = s.MailInvoice(eml(attached("a.pdf", "%PDF a"), attached("b.pdf", "%PDF b"))); err == nil || !strings.Contains(err.Error(), "a.pdf, b.pdf") {
		t.Fatal(err)
	}
	if _, err = s.MailInvoice(eml(text)); err == nil {
		t.Fatal("mail without invoice")
	}
	for _, bad := range []string{"", "%%%", base64.StdEncoding.EncodeToString([]byte("kein Mailkopf"))} {
		if _, err = s.ReadMail(bad); err == nil {
			t.Fatal("read", bad)
		}
	}
	// Nesting does not run away.
	deep := "Content-Type: text/plain\r\n\r\nx"
	for i := 0; i < 30; i++ {
		deep = "Content-Type: multipart/mixed; boundary=b" + strings.Repeat("a", i) + "\r\n\r\n--b" + strings.Repeat("a", i) + "\r\n" + deep + "\r\n--b" + strings.Repeat("a", i) + "--"
	}
	if _, err = s.ReadMail(eml(deep)); err == nil {
		t.Fatal("deep nesting accepted")
	}
}
