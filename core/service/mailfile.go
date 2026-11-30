package service

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"path/filepath"
	"strings"
	"time"
)

// An e-mail can prove a movement of money. The original is kept as it is; what
// the app reads from it only fills in forms. Nothing in a mail is ever loaded
// from the internet or run.

const (
	maxMailSize  = 20 << 20
	maxMailParts = 200
	maxMailDepth = 10
	maxMailText  = 4000
)

// MailAttachment is a file inside a mail.
type MailAttachment struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int    `json:"size"`
	// Invoice tells whether the file can be an invoice (PDF or XML).
	Invoice bool `json:"invoice"`
	data    []byte
}

// MailFile is what the app reads from an e-mail.
type MailFile struct {
	Subject     string           `json:"subject"`
	FromName    string           `json:"fromName"`
	FromAddress string           `json:"fromAddress"`
	Date        string           `json:"date"`
	Text        string           `json:"text"`
	Attachments []MailAttachment `json:"attachments"`
}

var errMail = errors.New("Die E-Mail lässt sich nicht lesen. Speichere sie in deinem Mailprogramm als .eml-Datei.")

func decodeHeader(v string) string {
	if out, err := new(mime.WordDecoder).DecodeHeader(v); err == nil {
		v = out
	}
	return strings.Join(strings.Fields(strings.ToValidUTF8(v, "")), " ")
}

func parseMail(data []byte) (MailFile, error) {
	out := MailFile{Attachments: []MailAttachment{}}
	if len(data) == 0 || len(data) > maxMailSize {
		return out, errMail
	}
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil || msg.Header.Get("From") == "" {
		return out, errMail
	}
	out.Subject = decodeHeader(msg.Header.Get("Subject"))
	if from, err := msg.Header.AddressList("From"); err == nil && len(from) > 0 {
		out.FromName, out.FromAddress = decodeHeader(from[0].Name), from[0].Address
	}
	if date, err := msg.Header.Date(); err == nil {
		out.Date = date.Local().Format(time.DateOnly)
	}
	parts := 0
	if err = readMailPart(&out, msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), "", msg.Body, &parts, 0); err != nil {
		return out, err
	}
	return out, nil
}

func readMailPart(out *MailFile, contentType, encoding, disposition string, body io.Reader, parts *int, depth int) error {
	if *parts++; *parts > maxMailParts || depth > maxMailDepth {
		return errMail
	}
	kind, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		kind, params = "text/plain", map[string]string{}
	}
	if strings.HasPrefix(kind, "multipart/") {
		r := multipart.NewReader(body, params["boundary"])
		for {
			p, err := r.NextRawPart()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return errMail
			}
			if err = readMailPart(out, p.Header.Get("Content-Type"), p.Header.Get("Content-Transfer-Encoding"), p.Header.Get("Content-Disposition"), p, parts, depth+1); err != nil {
				return err
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	}
	data, err := io.ReadAll(io.LimitReader(body, maxMailSize+1))
	if err != nil || len(data) > maxMailSize {
		return errMail
	}
	way, named, _ := mime.ParseMediaType(disposition)
	name := decodeHeader(firstNonEmpty(named["filename"], params["name"]))
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "/" {
		name = ""
	}
	if name == "" && way != "attachment" {
		if kind == "text/plain" && out.Text == "" {
			out.Text = mailText(data, params["charset"])
		}
		return nil
	}
	a := MailAttachment{Name: firstNonEmpty(name, "Anhang"), Type: kind, Size: len(data), data: data}
	switch strings.ToLower(filepath.Ext(a.Name)) {
	case ".pdf":
		a.Invoice = bytes.HasPrefix(data, []byte("%PDF"))
	case ".xml":
		a.Invoice = true
	}
	out.Attachments = append(out.Attachments, a)
	return nil
}

func mailText(data []byte, charset string) string {
	text := string(data)
	switch strings.ToLower(charset) {
	case "iso-8859-1", "iso-8859-15", "windows-1252":
		runes := make([]rune, len(data))
		for i, b := range data {
			runes[i] = rune(b)
		}
		text = string(runes)
	}
	runes := []rune(strings.TrimSpace(strings.ToValidUTF8(text, "")))
	return string(runes[:min(len(runes), maxMailText)])
}

func decodeMail(encoded string) (MailFile, error) {
	if len(encoded) > base64.StdEncoding.EncodedLen(maxMailSize) {
		return MailFile{}, errors.New("Dateien bis 20 MB werden unterstützt.")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return MailFile{}, errMail
	}
	return parseMail(data)
}

// ReadMail shows what an e-mail (.eml) holds, without storing anything.
func (s *InvoiceService) ReadMail(encoded string) (MailFile, error) {
	return decodeMail(encoded)
}

// MailInvoiceFile is the invoice attached to an e-mail.
type MailInvoiceFile struct {
	Filename string `json:"filename"`
	Encoded  string `json:"encoded"`
}

// MailInvoice returns the one invoice attached to an e-mail: the XML when there
// is one, else the PDF. With several the user has to choose.
func (s *InvoiceService) MailInvoice(encoded string) (MailInvoiceFile, error) {
	m, err := decodeMail(encoded)
	if err != nil {
		return MailInvoiceFile{}, err
	}
	var xml, all []MailAttachment
	for _, a := range m.Attachments {
		if !a.Invoice {
			continue
		}
		all = append(all, a)
		if strings.EqualFold(filepath.Ext(a.Name), ".xml") {
			xml = append(xml, a)
		}
	}
	pick := all
	if len(xml) == 1 {
		pick = xml
	}
	switch len(pick) {
	case 0:
		return MailInvoiceFile{}, errors.New("An dieser E-Mail hängt keine Rechnung als PDF oder XML. Als Nachweis kannst du sie unter „Von Hand erfassen“ anhängen.")
	case 1:
		return MailInvoiceFile{Filename: pick[0].Name, Encoded: base64.StdEncoding.EncodeToString(pick[0].data)}, nil
	}
	names := []string{}
	for _, a := range pick {
		names = append(names, a.Name)
	}
	return MailInvoiceFile{}, errors.New("An dieser E-Mail hängen mehrere Dateien: " + strings.Join(names, ", ") + ". Speichere die Rechnung aus der E-Mail und füge sie einzeln hinzu.")
}
