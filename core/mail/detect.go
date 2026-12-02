package mail

import (
	"context"
	"net"
	"strings"
	"time"
)

const detectTimeout = 4 * time.Second

// Addresses at the provider's own domain, recognised without a network request.
var providerDomains = map[string]string{
	"gmail.com": "gmail", "googlemail.com": "gmail",
	"outlook.com": "outlook", "outlook.de": "outlook", "hotmail.com": "outlook", "hotmail.de": "outlook",
	"live.com": "outlook", "live.de": "outlook", "msn.com": "outlook",
	"icloud.com": "icloud", "me.com": "icloud", "mac.com": "icloud",
	"gmx.de": "gmx", "gmx.net": "gmx", "gmx.at": "gmx", "gmx.ch": "gmx",
	"web.de":      "webde",
	"t-online.de": "telekom", "magenta.de": "telekom",
}

// Hosts that receive mail for customers' own domains.
var providerHosts = []struct{ suffix, preset string }{
	{".google.com", "gmail"}, {".googlemail.com", "gmail"},
	{".mail.protection.outlook.com", "microsoft365"}, {".mx.microsoft", "microsoft365"},
	{".ionos.de", "ionos"}, {".ionos.com", "ionos"}, {".kundenserver.de", "ionos"},
	{".rzone.de", "strato"}, {".strato.de", "strato"},
}

type mxLookup func(context.Context, string) ([]*net.MX, error)

// DetectPreset finds the provider behind an address: well-known domains from a
// list, other domains by the mail servers their DNS entry names. Only the
// domain is looked up, never the address. It returns "" when the provider is
// unknown or the device is offline; the user then chooses.
func DetectPreset(ctx context.Context, address string) string {
	return detectPreset(ctx, address, net.DefaultResolver.LookupMX)
}

func detectPreset(ctx context.Context, address string, lookup mxLookup) string {
	parsed, err := parseAddress(strings.TrimSpace(address), "Absenderadresse")
	if err != nil {
		return ""
	}
	domain := strings.ToLower(parsed[strings.LastIndex(parsed, "@")+1:])
	if id, ok := providerDomains[domain]; ok {
		return id
	}
	ctx, cancel := context.WithTimeout(ctx, detectTimeout)
	defer cancel()
	servers, err := lookup(ctx, domain+".")
	if err != nil {
		return ""
	}
	for _, server := range servers {
		host := "." + strings.TrimSuffix(strings.ToLower(server.Host), ".")
		for _, known := range providerHosts {
			if strings.HasSuffix(host, known.suffix) {
				return known.preset
			}
		}
	}
	return ""
}
