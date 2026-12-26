package notifications

import (
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/oracle"
)

func TestRecordRules(t *testing.T) {
	table := oracle.Create(t, "rules/notification-text.tsv", "input", "text", "given name")
	for _, value := range []string{"", " a  b ", "a\nb\tc", "a\x00b", "a\u0085b", "a\u200bb", "a\u200db", "a\u202eb", "a\u2028b", "a\ufffdb", "a\xffb", "a\u034fb", "a\ufe0fb", "a\u2800b", "\u200b", "👩\u200d💻", "\u00a0a\u3000",
		strings.Repeat("x", 60), strings.Repeat("x", 61), strings.Repeat("é", 61), strings.Repeat("x", 58) + " yz", strings.Repeat("x", 57) + "  yzw", strings.Repeat("😀", 61)} {
		table.Row(value, cleanNotificationText(value), notificationGivenName(value))
	}
}
