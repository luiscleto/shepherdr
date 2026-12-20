package tickets

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// ownNames are the choices Shepherdr lists beside projects, such as in the
// filter, so no project can have one. The browser writes them.
var ownNames = []string{
	"All projects and spaces", "All projects and workspaces", "No project",
	"Follow its space", "Follow its workspace", "Closed spaces", "Closed workspaces",
}

// lookalikes are other characters that look like a letter in ownNames.
// Compatibility forms, accents and case are handled too. An i and an l
// count as one letter, because a capital I looks like an l.
var lookalikes = map[rune]string{
	'a': "аαɑᴀꓮᎪ",
	'c': "сϲᴄꓚᏟ",
	'd': "ԁɗđᴅꓓᎠ",
	'e': "еεҽɛᴇꓰᎬ",
	'f': "ƒꞙꜰꓝϝ",
	'j': "јϳȷᴊꓙᎫ",
	'k': "кκᴋꓗᏦ",
	'l': "iіιɩıӏłɪʟ1|ǀ∣ⅼꓡꓲᏞ",
	'n': "νոɴꓠп",
	'o': "оοσօøᴏ0ꓳⲟ",
	'p': "рρᴘꓑᏢ",
	'r': "гᴦʀꓣᏒ",
	's': "ѕꜱꓢᏚƽ",
	't': "тτᴛꓔᎢŧ",
	'w': "ԝωѡᴡꓪᎳ",
}

var plainLetter = func() map[rune]rune {
	plain := map[rune]rune{}
	for letter, others := range lookalikes {
		for _, other := range others {
			plain[other], plain[unicode.ToLower(other)] = letter, letter
		}
	}
	return plain
}()

func plain(r rune) rune {
	r = unicode.ToLower(r)
	if letter, found := plainLetter[r]; found {
		return letter
	}
	return r
}

// looksLike reports a name that can't be told from one of Shepherdr's own.
func looksLike(name, own string) bool { return skeleton(name) == skeleton(own) }

// skeleton reads look-alikes both before and after NFKD, which turns some of
// them, such as ϲ, into a letter that isn't one.
func skeleton(name string) string {
	name = strings.Map(func(r rune) rune {
		if unseen(r) || unicode.In(r, unicode.Mn, unicode.Variation_Selector) {
			return -1
		}
		return plain(r)
	}, norm.NFKD.String(strings.Map(plain, name)))
	return strings.Join(strings.Fields(name), " ")
}
