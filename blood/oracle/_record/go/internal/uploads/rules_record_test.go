package uploads

import (
	"strconv"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/oracle"
)

func TestRecordRules(t *testing.T) {
	sizes := oracle.Create(t, "rules/parse-size.tsv", "input", "bytes", "error")
	for _, value := range []string{"1", "0", "-1", "+1", "01", "1_000", "", "KiB", "1KiB", "1kib", "1 KiB", "1KB", "2MiB", "3GiB", "1.5GiB", "0x10", "9223372036854775807", "9223372036854775808", "9007199254740991KiB", "9007199254740992KiB", "8589934591GiB", "8589934592GiB", "1KiBKiB", "1TiB", "none", "１"} {
		size, err := ParseSize(value)
		sizes.Row(value, strconv.FormatInt(size, 10), oracle.Failed(err))
	}
	names := oracle.Create(t, "rules/upload-names.tsv", "function", "input", "output")
	for _, value := range []string{"", ".", "..", "a.png", "/etc/passwd", `C:\x\a.png`, "a/", "a b.txt", " a ", "a\nb", "a\x1b[200~b", "a\u200bb", "a\u200db", "a\u202eb", "a\u2028b", "a\xffb", "\xff", "é.png", "e\u0301", "日本語.txt", "👩\u200d💻", "a'b\"c$d`e;f|g&h<i>j(k)l*m?n[o]p{q}r!s#t~u=v%w^x,y+z@", ".shepherdr", markerName, "-rf", "--", "_a_", "lantern / art", "Ⅷ½²", "٣", "\u00a0a b",
		strings.Repeat("x", 31) + "é", strings.Repeat("x", 30) + "éa", strings.Repeat("x", 33), strings.Repeat("日", 11), strings.Repeat("a ", 20), strings.Repeat("x", 31) + "-y"} {
		names.Row("file name", value, safeBasename(value))
		names.Row("folder label", value, safeLabel(value))
		names.Row("path text", value, oracle.Failed(ValidatePathText(value)))
	}
}
