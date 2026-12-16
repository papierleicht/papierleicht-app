package service

import (
	"strings"
	"testing"
)

// Everyday hints state the rule in words. Paragraphs and sections of the
// administrative guidelines stay out of them; § 19 is the name of a rule and
// may stand where it does.
func TestEverydayHintsNameNoParagraphs(t *testing.T) {
	banTitle, ban := CashRuleText(CashRuleBan)
	dueTitle, due := CashRuleText(CashRuleDueDiligence)
	for name, text := range map[string]string{
		"prepaid":        prepaidMessage,
		"on payment":     onPaymentMessage,
		"advance open":   advanceOpenMessage,
		"advance due":    advanceDueMessage,
		"cash ban":       banTitle + " " + ban,
		"cash diligence": dueTitle + " " + due,
	} {
		for _, source := range []string{"§", "UStAE", "Abs.", "Verordnung (EU)"} {
			if strings.Contains(text, source) {
				t.Errorf("%s names %q: %s", name, source, text)
			}
		}
	}
}
