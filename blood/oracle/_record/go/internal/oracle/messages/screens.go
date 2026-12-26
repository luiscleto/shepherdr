package main

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// sample is output for the emulator. With reflow, the window changes after it.
type sample struct {
	name   string
	writes []string
	reflow bool
}

// emulatorReset stands for reset and clear, which the page calls before a
// complete frame.
const emulatorReset = "<reset>"

func screenSamples() []sample {
	one := func(name, bytes string) sample { return sample{name: name, writes: []string{bytes}} }
	flowing := func(name, bytes string) sample { return sample{name: name, writes: []string{bytes}, reflow: true} }
	long := ""
	for index := range 14 {
		long += fmt.Sprintf("word%02d ", index)
	}
	colors := ""
	for index := range 16 {
		code := index
		if index > 7 {
			code += 52
		}
		colors += fmt.Sprintf("\x1b[%dmf%x\x1b[0m\x1b[%dm%x \x1b[0m", 30+code, index, 40+code, index)
	}
	extended := ""
	for index := 16; index < 256; index += 23 {
		extended += fmt.Sprintf("\x1b[38;5;%dmx\x1b[0m\x1b[48;5;%dmy\x1b[0m", index, index)
	}
	attributes := ""
	for _, code := range []string{"1", "2", "3", "4", "5", "7", "8", "9", "21", "53", "4:2", "4:3", "4:4", "4:5", "4;58;5;1", "4;58:2::255:0:0", "1;2", "7;31;42", "2;32", "1;30", "8;7"} {
		attributes += "\x1b[" + code + "ma\x1b[0m "
	}
	return []sample{
		one("lines and controls", "one\r\ntwo\nthree\rTHR\bX\r\na\tb\tc\r\nbell\x07end\vdown\fagain\r\n\x00\x01nul\x7f\x1b"),
		one("index and reverse index", "a\r\nb\x1bDc\x1bEd\x1b[H\x1bMtop"),
		flowing("a long line", long),
		flowing("a long line, then more", long+"\r\nshort\r\n"+strings.Repeat("0123456789", 9)+"\r\nend"),
		flowing("wide characters at the edge", strings.Repeat("ab日本", 16)),
		flowing("coloured text that wraps", "\x1b[41m"+strings.Repeat("red ", 20)+"\x1b[0m\r\n\x1b[44mto the end\x1b[K\x1b[0m"),
		flowing("more lines than the screen", strings.Repeat("abcdefghij\r\n", 14)+long),
		flowing("the cursor in the middle of a wrapped line", long+"\x1b[2;5H"),
		flowing("the alternate screen", "main "+long+"\x1b[?1049h\x1b[H"+long+"\x1b[3;3Halt"),
		one("no wrapping (?7l)", "\x1b[?7l"+long+"END\x1b[?7h"),
		one("the last column, then text", "\x1b[1;200Hx\x1b[Dy\r\nz\x1b[2;200Hxw"),
		one("16 colours", colors),
		one("bright colours and bold", "\x1b[1;34mbold blue\x1b[22m plain\x1b[94m bright\x1b[39m\x1b[1m default"),
		one("256 colours", extended),
		one("full colour", "\x1b[38;2;10;20;30ma\x1b[48;2;200;210;220mb\x1b[0m\x1b[38:2::1:2:3mc\x1b[38:2:1:2:3md\x1b[38;2;300;0;0me\x1b[0m\x1b[48:5:1mf\x1b[38;5mg\x1b[0;38;2;255;255;255;48;2;255;255;255mwhite on white\x1b[0m"),
		one("low contrast", "\x1b[30mblack\x1b[90m grey\x1b[31;41m red on red\x1b[0m\x1b[38;5;236m dark\x1b[0m\x1b[38;2;16;23;21m same as the background\x1b[0m\r\n\x1b[37;47mwhite on white\x1b[97;107m bright\x1b[30;47m black on white\x1b[0;7m inverse\x1b[31m red\x1b[0m\r\n\x1b[2mdim\x1b[31m red\x1b[90m grey\x1b[0m\x1b[38;2;128;128;128;48;2;120;120;120mmiddle grey\x1b[0m"),
		one("attributes", attributes),
		one("attributes that end", "\x1b[1;3;4;7;9;31mall\x1b[22mno bold\x1b[23mno italic\x1b[24mno line\x1b[27mno inverse\x1b[29mno strike\x1b[39mno colour\x1b[m"),
		one("erasing with a background", "\x1b[42mgreen\x1b[K\r\n\x1b[2Kx\r\n\x1b[0mabc\x1b[42m\x1b[2D\x1b[X\x1b[P\x1b[2@\x1b[0m"),
		flowing("wide and joined characters", "日本語 한국어 ＡＢ\r\n👍👍🏽👨\u200d👩\u200d👧🇵🇹🇵e\u0301\r\n✍️✍1️⃣☺︎☺️\r\nก็า नि ক্ষ\r\nمرحبا שלום"),
		one("characters of doubtful width", "§±×÷αЖ│─█▌…“”’–—→■◆①Ⅳ\r\n½°®™€¥￥\u00adx\u200by\u2060z\ufeffw\r\n\u0300first\u0301\r\n🫨🪿\U0001fae9\ue0b0\uf8ff\U000f0000"),
		one("Hangul letters that join", "\u1112\u1161\u11ab|\u1100|\u1161|\u3131"),
		one("bytes that aren't UTF-8", "a\xffb\xc3(c\xe2\x82d\xf0\x9f\x91e\xed\xa0\x80f\xc0\x80g\xf4\x90\x80\x80h\xc2\x9b31mi"),
		{name: "characters cut into pieces", writes: []string{"a\xe6", "\x97", "\xa5b\xf0\x9f", "\x91\x8d", "\xf0\x9f\x8f\xbd", "e", "\u0301", "\x1b[3", "1mred\x1b", "[0m"}},
		{name: "an emoji and what joins it, apart", writes: []string{"👩", "\u200d", "💻", "|🇵", "🇹|✍", "\ufe0f|"}},
		one("overwriting half of a wide character", "日本語\x1b[1;2HX\x1b[1;5HY\x1b[2;1H日本\x1b[2;2H\x1b[P\x1b[3;1H日本\x1b[3;2H\x1b[X"),
		one("moving the cursor", "\x1b[5;5Ha\x1b[2Ab\x1b[3Bc\x1b[4Cd\x1b[9De\x1b[2Ef\x1b[1Fg\x1b[12Gh\x1b[2di\x1b[3;3fj\x1b[99;99Hk\x1b[0;0Hl\x1b[3ax\x1b[2ey\x1b[4`z"),
		one("saving the cursor", "ab\x1b[31m\x1b7\x1b[4;4H\x1b[0mx\x1b8y\x1b[0m\x1b[s\x1b[5;5Hz\x1b[uw"),
		one("a scrolling region", "1\r\n2\r\n3\r\n4\r\n5\r\n6\x1b[2;4r\x1b[4;1Ha\nb\nc\x1b[2;1H\x1bMd\x1b[?6h\x1b[1;1He\x1b[9;1Hf\x1b[?6l\x1b[r"),
		one("inserting and deleting", "abcdef\r\nghijkl\r\nmnopqr\r\nstuvwx\x1b[1;3H\x1b[2@\x1b[2;3H\x1b[2P\x1b[3;1H\x1b[L\x1b[5;1H\x1b[M\x1b[1;1H\x1b[4hINS\x1b[4l"),
		one("erasing the screen", "aaaa\r\nbbbb\r\ncccc\r\ndddd\x1b[2;3H\x1b[1J\x1b[3;3H\x1b[J"),
		one("erasing a line", "aaaaaa\r\nbbbbbb\r\ncccccc\x1b[1;3H\x1b[K\x1b[2;3H\x1b[1K\x1b[3;3H\x1b[2K"),
		one("erasing the scrollback", strings.Repeat("x\r\n", 25)+"\x1b[3J"),
		one("clearing the screen into the scrollback", "one\r\ntwo\r\nthree\x1b[2Jfour"),
		one("scrolling up and down", "1\r\n2\r\n3\r\n4\x1b[2S\x1b[1T"),
		one("tab stops", "\x1b[3g\x1b[1;5H\x1bH\x1b[1;9H\x1bH\r\ta\tb\tc\r\n\x1b[2Id\x1b[Ze\x1b[!p"),
		one("repeating", "ab\x1b[5bc日\x1b[2b"),
		one("a screen full of E", "\x1b#8"),
		one("line drawing", "\x1b(0lqqk\r\nx  x\r\nmqqj\x1b(B lq\x0e\x1b)0lq\x0fq"),
		one("cursor shapes: bar", "abc\x1b[5 q"),
		one("cursor shapes: underline", "abc\x1b[4 q"),
		one("cursor shapes: block", "abc\x1b[2 q\x1b[2D"),
		one("a hidden cursor", "abc\x1b[?25l"),
		one("the cursor's colour", "abc\x1b]12;#ff0000\x07"),
		one("changed colours", "\x1b]4;1;#00ff00\x07\x1b[31mred is green\x1b[0m\x1b]10;rgb:ff/00/00\x07 text\x1b]11;#ffffff\x07 page"),
		{name: "what the emulator's own reset keeps", writes: []string{"abc\x1b[31m\x1b[?25l\x1b]12;#ff0000\x07\x1b]4;1;#00ff00\x07", emulatorReset, "\x1b[31mred", "\x1b[?25h"}},
		one("reversed screen (?5h)", "abc\x1b[?5h"),
		one("titles, notices and unknown strings", "a\x1b]0;title\x07b\x1b]2;title\x1b\\c\x1b]9;note\x07d\x1b]7501;state=working\x07e\x1b]133;A\x07f\x1b_app\x1b\\g\x1b^pm\x1b\\h\x1bXsos\x1b\\i\x1bPunknown\x1b\\j\x1b[?9999hk\x1b[1;2;3zl\x1b(Zm"),
		one("a picture (sixel) and a Kitty picture", "a\x1bPq#0;2;0;0;0~~\x1b\\b\x1b_Gf=24,s=1,v=1;AAAA\x1b\\c"),
		one("a string that never ends", "a\x1b]0;title and everything\r\nafter"),
		one("a string cut off by a new sequence", "a\x1b]0;tit\x1b[31mle\x1b[0m b\x1bP1;2\x18c\x1b[3\x1amd"),
		one("links", "\x1b]8;;https://example.com/a?b=c\x1b\\link\x1b]8;;\x1b\\ plain \x1b]8;id=1;https://example.com\x07x\x1b]8;;\x07 https://example.com/plain"),
		one("drawing held back (?2026h) and let go", "a\x1b[?2026hb\r\nc\x1b[?2026ld"),
		one("a full reset", "\x1b[31mred\x1b[?1049hx\x1bcafter"),
		one("a soft reset", "\x1b[31;1m\x1b[?25l\x1b[2;3r\x1b[?6h\x1b[!pafter"),
		one("many parameters", "\x1b["+strings.Repeat("1;", 40)+"31mred\x1b[0m \x1b[999999999Cx\x1b[1;1H\x1b[-1Cy"),
	}
}

// screens writes the samples whose window changes to reflow.tsv, and the others
// to screens.tsv.
func (w *world) screens(t *webPage, out, name string, reflow bool) {
	table := newSheet(name, "sample", "step", "row", "text", "widths", "looks", "painted")
	first := t.first
	// The cursor is held in the first half of its blink.
	t.run("document.head.append(Object.assign(document.createElement('style'), {textContent: '.xterm-cursor { animation: none !important; }'}))")
	all := screenSamples()
	if !reflow {
		seed, err := base64.StdEncoding.DecodeString(first)
		check(err)
		all = append(all, sample{name: "what Herdr Core sends first", writes: []string{string(seed)}})
	}
	for _, each := range all {
		if each.reflow != reflow {
			continue
		}
		t.reset()
		for _, part := range each.writes {
			table.row(each.name, "written", "bytes", part, "", "", "")
			if part == emulatorReset {
				t.run("term.reset(); term.clear()")
				continue
			}
			t.write(part)
		}
		t.screen(table, each.name, "written")
		t.holds(each.name)
		if !each.reflow {
			continue
		}
		for _, window := range [][2]int{{260, 300}, {180, 300}, {560, 300}, {560, 220}, {420, 300}} {
			had := t.text("term.cols + ' ' + term.rows")
			t.window(window[0], window[1], 1, false)
			check(t.Wait("term.cols + ' ' + term.rows !== '" + had + "'"))
			t.screen(table, each.name, fmt.Sprintf("window %d by %d", window[0], window[1]))
			t.holds(each.name)
		}
	}
	t.take()
	table.save(out)
}
