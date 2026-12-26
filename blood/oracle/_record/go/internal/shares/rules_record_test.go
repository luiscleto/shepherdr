package shares

import (
	"maps"
	"slices"
	"strconv"
	"testing"

	"github.com/luiscleto/shepherdr/internal/oracle"
)

func TestRecordRules(t *testing.T) {
	sizes := oracle.Create(t, "rules/sizes.tsv", "bytes", "shown", "limit")
	for _, size := range []int64{0, 1, 512, 999, 1000, 1023, 1024, 1049, 1050, 1051, 1149, 1150, 1151, 1250, 1350, 1450, 1536, 1949, 1950, 1951, 9949, 9950, 9951, 9999, 10000, 10499, 10500, 10501, 11500, 12500, 96400, 99500, 999499, 999500, 999999, 1000000, 1048575, 1048576, 1050000, 1150000, 1250000, 9950000, 10500000, 11500000, 999500000, 999999999, 1000000000, 1050000000, 1073741824, 1099511627776, 10500000000, 1125899906842624, 9223372036854775807} {
		sizes.Row(strconv.FormatInt(size, 10), FormatSize(size), formatLimit(size))
	}
	types := oracle.Create(t, "rules/file-types.tsv", "name", "content type", "kind", "tag")
	names := []string{"", "a", ".", ".png", "a.", "a.PNG", "a.b.Jpeg", "a.png ", "dir.png/a", "a.html", "a.md", "a.MARKDOWN", "a.tar.gz", "a.ıco", "a.ſvg", "a.webﬁ", "a.K", "a.\u212a", "a.x-y", "a.abcd", "a.abcde", "a.é", "a.json", "a.7z"}
	for _, ext := range slices.Sorted(maps.Keys(fileTypes)) {
		names = append(names, "a."+ext)
	}
	for _, ext := range slices.Sorted(maps.Keys(textExtensions)) {
		names = append(names, "a."+ext)
	}
	for _, name := range names {
		contentType, kind := TypeOf(name)
		types.Row(name, contentType, string(kind), Tag(name))
	}
}
