package store

import (
	"errors"
	"strings"
)

// checkSelfProof validates an Eigenbeleg: an entry that is its own proof has
// to say what it was for (GoBD Rz. 61, 94). The reason is up to the user.
func checkSelfProof(self bool, reason *string, note string) error {
	*reason = strings.TrimSpace(*reason)
	if !self {
		*reason = ""
		return nil
	}
	if strings.TrimSpace(note) == "" {
		return errors.New("Schreib dazu, wofür das war. Ohne Beleg ist diese Angabe nötig.")
	}
	if len([]rune(*reason)) > 200 {
		return errors.New("Fasse den Grund in höchstens 200 Zeichen zusammen.")
	}
	return nil
}

var euMembers = map[string]bool{"AT": true, "BE": true, "BG": true, "CY": true, "CZ": true, "DK": true, "EE": true, "ES": true, "FI": true, "FR": true, "GR": true, "EL": true, "HR": true, "HU": true, "IE": true, "IT": true, "LT": true, "LU": true, "LV": true, "MT": true, "NL": true, "PL": true, "PT": true, "RO": true, "SE": true, "SI": true, "SK": true}

func otherEU(country string) bool { return euMembers[country] }
