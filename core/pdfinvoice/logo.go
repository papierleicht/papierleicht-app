package pdfinvoice

import (
	"fmt"
	"html/template"
	"os"

	"papierleicht.de/core/invoicelogo"
	"papierleicht.de/core/model"
)

// Only the issuer snapshot (or current settings for drafts) supplies a logo.
// Received invoices are rendered without an issuer and never show our logo.
func issuerLogo(issuer *model.Company) (*invoicelogo.Logo, error) {
	if issuer == nil {
		return nil, nil
	}
	return invoicelogo.Decode(issuer.Logo)
}

// contentWidthMM is the width between the margins of a page. Beside the
// sender, the logo has its column of the letterhead.
const (
	contentWidthMM = 170.0
	logoColumnMM   = contentWidthMM * 0.46
)

// documentHead is the head of a document as its issuer designed it. What it
// leaves out, the document states elsewhere: the sender in the return address
// and in the footer, the title and number above the content.
type documentHead struct {
	Layout string
	// ShowSender prints the name and address.
	ShowSender bool
	// Logo holds the attributes of the image, "" without a logo.
	Logo template.HTMLAttr
	// LogoIndent places the logo in its column or on the page.
	LogoIndent template.CSS
	// LogoFirst places the logo left of the sender, Centered above it.
	LogoFirst, Centered bool
}

// Both renderers get the same fixed millimetres, computed from the stored
// pixels, so preview and PDF place the logo identically.
func headOf(issuer *model.Company, source template.HTMLAttr, logo *invoicelogo.Logo) documentHead {
	var design model.DocumentDesign
	if issuer != nil {
		design = issuer.Design
	}
	head := documentHead{Layout: design.Layout, ShowSender: !design.HideSender}
	if source == "" || logo == nil {
		return head
	}
	head.LogoFirst = design.LogoPosition == model.LogoLeft
	head.Centered = design.LogoPosition == model.LogoCenter
	scale := design.LogoScale
	if scale == 0 {
		scale = model.DefaultLogoScale
	}
	width, height := logo.PrintSize(max(scale, model.MinLogoScale), head.ShowSender)
	column := contentWidthMM
	if head.ShowSender && !head.Centered {
		column = logoColumnMM
	}
	indent := column - width
	switch {
	case head.LogoFirst:
		indent = 0
	case head.Centered:
		indent /= 2
	}
	head.LogoIndent = template.CSS(fmt.Sprintf("margin-left:%.2fmm", indent))
	head.Logo = source + template.HTMLAttr(fmt.Sprintf(` alt="" style="width:%.2fmm;height:%.2fmm"`, width, height))
	return head
}

// htmlbag reads images from the filesystem. The private temporary file is
// removed by the caller immediately after rendering.
func logoImageFile(logo *invoicelogo.Logo) (string, error) {
	if logo == nil {
		return "", nil
	}
	f, err := os.CreateTemp("", "ers-logo-*.png")
	if err != nil {
		return "", err
	}
	_, err = f.Write(logo.PNG)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
