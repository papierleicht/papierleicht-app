package service

import (
	"bytes"
	"regexp"
)

// DocumentExtension guesses the file extension of a stored document from its
// first bytes; "" if it is none of the known kinds.
func DocumentExtension(data []byte) string {
	switch trimmed := bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), " \t\r\n"); {
	case bytes.HasPrefix(data, []byte("%PDF")):
		return ".pdf"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return ".jpg"
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		return ".png"
	case len(data) > 12 && string(data[4:8]) == "ftyp":
		return ".heic"
	case bytes.HasPrefix(trimmed, []byte("<")):
		return ".xml"
	case mailHead.Match(data[:min(len(data), 2048)]):
		return ".eml"
	}
	return ""
}

// mailHead is a header line only an e-mail starts with.
var mailHead = regexp.MustCompile(`(?mi)^(received|return-path|message-id|mime-version|from|delivered-to):\s`)
