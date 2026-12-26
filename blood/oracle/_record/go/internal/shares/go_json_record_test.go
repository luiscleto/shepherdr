package shares_test

import (
	"bytes"
	"encoding/json"
	"errors"
	. "github.com/luiscleto/shepherdr/internal/oracle"
	"io"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
)

type inner struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// sample has a field of every kind the stored files and messages use.
type sample struct {
	Text      string            `json:"text"`
	RequestID uint64            `json:"request_id"`
	Number    int               `json:"number"`
	Key       string            `json:"key"`
	Small     uint32            `json:"small"`
	Flag      bool              `json:"flag"`
	Real      float64           `json:"real"`
	Maybe     *string           `json:"maybe"`
	Inner     inner             `json:"inner"`
	Pointer   *inner            `json:"pointer"`
	List      []string          `json:"list"`
	Items     []inner           `json:"items"`
	Map       map[string]string `json:"map"`
	Raw       json.RawMessage   `json:"raw"`
	Bytes     []byte            `json:"bytes"`
	At        time.Time         `json:"at"`
	Later     *time.Time        `json:"later"`
	Kept      string            `json:"-"`
}

// shown is a sample without the fields that kept their first value, so a
// written `null` or `[]` is one that was read.
type shown struct {
	Text      string            `json:"text,omitzero"`
	RequestID uint64            `json:"request_id,omitzero"`
	Number    int               `json:"number,omitzero"`
	Key       string            `json:"key,omitzero"`
	Small     uint32            `json:"small,omitzero"`
	Flag      bool              `json:"flag,omitzero"`
	Real      float64           `json:"real,omitzero"`
	Maybe     *string           `json:"maybe,omitzero"`
	Inner     inner             `json:"inner,omitzero"`
	Pointer   *inner            `json:"pointer,omitzero"`
	List      []string          `json:"list,omitzero"`
	Items     []inner           `json:"items,omitzero"`
	Map       map[string]string `json:"map,omitzero"`
	Raw       json.RawMessage   `json:"raw,omitzero"`
	Bytes     []byte            `json:"bytes,omitzero"`
	At        time.Time         `json:"at,omitzero"`
	Later     *time.Time        `json:"later,omitzero"`
	Kept      string            `json:"-"`
}

type omitting struct {
	Text    string            `json:"text,omitempty"`
	Number  int               `json:"number,omitempty"`
	Flag    bool              `json:"flag,omitempty"`
	Maybe   *string           `json:"maybe,omitempty"`
	Inner   inner             `json:"inner,omitempty"`
	Pointer *inner            `json:"pointer,omitempty"`
	List    []string          `json:"list,omitempty"`
	Map     map[string]string `json:"map,omitempty"`
	At      time.Time         `json:"at,omitempty"`
}

// strings that a JSON writer, a quoter or a text rule can get wrong.
var strs = []string{
	"", "plain", " ", "a\"b", `a\b`, "a/b", "<b>&amp;</b>", "'", "\u2028", "\u2029", "a\u2028b\u2029c",
	"\x00", "\x01\x02\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x1b\x1f", "\x7f", "\u0080\u0085\u009f", "\u00a0", "\u00ad",
	"é", "e\u0301", "日本語", "😀", "👩\u200d💻", "\u200b\u200c\u200d\u200e\u200f", "\u202a\u202e\u2066\u2069", "\ufeff",
	"\ufffd", "\ufffe\uffff", "\ue000", "\U0010ffff", "\U000e0001", "\u0378", "\U0001fae8", "\U0001f6d8",
	"\xff", "a\xffb", "\xff\xfe\xfd", "\xc3", "\xc3(", "\xe2\x82", "\xe2\x82x", "\xf0\x9f\x98", "\xed\xa0\x80", "\xed\xa0\xbd\xed\xb8\x80",
	"\xc0\xaf", "\xf4\x90\x80\x80", "\xf5\x80\x80\x80", "\x80\x80", "ok\xe2\x28\xa1ok",
}

func TestRecordJSONWrite(t *testing.T) {
	table := Create(t, "rules/json-write.tsv", "how", "input", "output", "error")
	row := func(how, input string, data []byte, err error) { table.Row(how, input, string(data), Failed(err)) }
	for _, value := range strs {
		data, err := json.Marshal(value)
		row("string", value, data, err)
		var out bytes.Buffer
		encoder := json.NewEncoder(&out)
		encoder.SetEscapeHTML(false)
		err = encoder.Encode(value)
		row("string-plain-line", value, out.Bytes(), err)
		data, err = json.Marshal(map[string]int{value: 1})
		row("map-key", value, data, err)
	}
	for _, value := range []string{"0", "-0", "1", "1.0", "0.1", "100", "123456789", "1e20", "1e21", "123456789012345680000", "1e-6", "1e-7", "1.5e-9", "1e100", "-1e-7",
		"1.7976931348623157e308", "5e-324", "0.30000000000000004", "1735141500000", "1735141500000.5", "NaN", "+Inf"} {
		number, err := strconv.ParseFloat(value, 64)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(number)
		row("float64", value, data, err)
	}
	whole := []struct {
		name  string
		value any
	}{
		{"int64 min", int64(math.MinInt64)}, {"int64 max", int64(math.MaxInt64)}, {"uint64 max", uint64(math.MaxUint64)},
		{"bytes 0 to 4", []byte{0, 1, 2, 3, 4}}, {"bytes fb ff", []byte{0xfb, 0xff}}, {"empty bytes", []byte{}}, {"nil bytes", []byte(nil)},
		{"nil list", []string(nil)}, {"empty list", []string{}}, {"nil map", map[string]string(nil)}, {"empty map", map[string]string{}},
		{"map order", map[string]int{"b": 1, "a": 2, "B": 3, "é": 4, "\uffff": 5, "😀": 6, "": 7, "10": 8, "9": 9}},
		{"zero sample", sample{}}, {"zero omitting", omitting{}},
		{"omitting with empty but not nil", omitting{List: []string{}, Map: map[string]string{}, Pointer: &inner{}, Maybe: new(string)}},
		{"raw message with spaces and <", sample{Raw: json.RawMessage(` { "b" : [ 1.0 , 1e3 , "<\u003c/\/" ] , "a" : null } `)}},
		{"raw message with bad UTF-8", sample{Raw: json.RawMessage("\"\xff\"")}},
		{"raw message with a repeated name", sample{Raw: json.RawMessage(`{"a":1,"a":2}`)}},
		{"raw message that is broken", sample{Raw: json.RawMessage(`{"a":}`)}},
		{"raw message that is empty", sample{Raw: json.RawMessage{}}},
	}
	for _, each := range whole {
		data, err := json.Marshal(each.value)
		row("value", each.name, data, err)
		data, err = json.MarshalIndent(each.value, "", "  ")
		row("value-indent-2", each.name, data, err)
	}
	// Any document read without types and written again: names sorted, last one
	// kept, numbers as they were spelled.
	for _, input := range []string{`{"b":1,"a":{"d":[],"c":{}},"b":2}`, `[1.0,1e3,-0,10000000000000000000000,0.10]`, `[[],[[]],{},{"a":[{}]},null,true,false]`, `"\ud83d\ude00\u00e9\/"`, ` [ 1 , 2 ] `} {
		decoder := json.NewDecoder(strings.NewReader(input))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(value)
		row("rewrite", input, data, err)
		data, err = json.MarshalIndent(value, "", "  ")
		row("rewrite-indent-2", input, data, err)
	}
}

var documents = []string{
	// whole documents
	``, ` `, `null`, `{}`, `[]`, `"x"`, `1`, `true`, ` { } `, "\t\r\n{}\n", "\u00a0{}", "\ufeff{}", "\x0c{}", `{`, `}`, `{]`, `{"text"`, `{"text":`, `{"text":"a"`, `{"text":"a",`, `{"text":"a",}`, `{,}`, `{"text" "a"}`, `{'text':'a'}`, `{text:"a"}`, `{"text":"a"/**/}`,
	`{"text":"a"}{"text":"b"}`, `{"text":"a"} x`, `{"text":"a"} {`, `{"text":"a"},`, `{"text":"a"}null`, "{\"text\":\"a\"}\x00", `nul`, `nulll`, `NULL`, `True`,
	// names
	`{"TEXT":"a"}`, `{"Text":"a","tEXT":"b"}`, `{"text":"a","TEXT":"b"}`, `{"TEXT":"a","text":"b"}`, `{"text":"a","text":"b"}`, `{"\u0074ext":"a"}`,
	`{"li\u017ft":["a"]}`, `{"liſt":["a"]}`, `{"\u212Aey":"a"}`, `{"Request_ID":1}`, `{"requestid":1}`, `{"request-id":1}`, `{"RequestID":1}`, `{"Kept":"a"}`, `{"kept":"a"}`, `{"-":"a"}`, `{"":"a"}`, "{\"te\xffxt\":\"a\"}", `{"text ":"a"}`,
	`{"extra":1}`, `{"extra":{"text":[1,{"b":null}]},"text":"a"}`, `{"text":"a","extra":}`, `{"inner":{"extra":1}}`, `{"inner":{"name":"a","NAME":"b"}}`, `{"items":[{"name":"a","extra":1}]}`,
	// repeated structured values
	`{"inner":{"name":"a"},"inner":{"count":2}}`, `{"pointer":{"name":"a"},"pointer":{"count":2}}`, `{"pointer":{"name":"a"},"pointer":null}`, `{"map":{"a":"1"},"map":{"b":"2"}}`, `{"list":["a","b"],"list":["c"]}`, `{"list":["a","b"],"list":null}`, `{"items":[{"name":"a","count":1}],"items":[{"count":2}]}`, `{"map":{"a":"1","a":"2"}}`, `{"list":["a","b"],"list":[null]}`,
	// null
	`{"text":null,"request_id":null,"number":null,"flag":null,"real":null,"maybe":null,"inner":null,"pointer":null,"list":null,"map":null,"raw":null,"bytes":null,"at":null,"later":null}`, `{"text":"a","text":null}`, `{"number":1,"number":null}`, `{"list":[null,"a"]}`, `{"items":[null]}`, `{"map":{"a":null}}`,
	// strings
	`{"text":"\u003c\/\b\f\n\r\t\"\\"}`, `{"text":"\ud83d\ude00"}`, `{"text":"\ud83d"}`, `{"text":"\ude00"}`, `{"text":"\ud83dx"}`, `{"text":"\ud83d\u0041"}`, `{"text":"\ud83d\ud83d\ude00"}`, `{"text":"\ufffd"}`, `{"text":"\u0000"}`, `{"text":"\uD83D\uDE00\u00E9"}`,
	`{"text":"\x41"}`, `{"text":"\u12"}`, `{"text":"\u12G4"}`, `{"text":"\'"}`, `{"text":"\`, "{\"text\":\"a\nb\"}", "{\"text\":\"a\tb\"}", "{\"text\":\"\x00\"}", "{\"text\":\"\x7f\"}", "{\"text\":\"\u2028\"}",
	"{\"text\":\"\xff\"}", "{\"text\":\"\xff\xfe\"}", "{\"text\":\"\xe2\x82\"}", "{\"text\":\"\xe2\x82x\"}", "{\"text\":\"\xed\xa0\x80\"}", "{\"text\":\"\xf0\x9f\x98\"}", "{\"extra\":\"\xff\"}", "\xff", "{\xff}",
	// numbers
	`{"number":0}`, `{"number":-0}`, `{"number":-1}`, `{"number":+1}`, `{"number":01}`, `{"number":-}`, `{"number":1.0}`, `{"number":1.5}`, `{"number":1.}`, `{"number":.5}`, `{"number":1e3}`, `{"number":1E+2}`, `{"number":1e}`, `{"number":"1"}`, `{"number":0x10}`, `{"number":9223372036854775807}`, `{"number":9223372036854775808}`, `{"number":-9223372036854775808}`, `{"number":-9223372036854775809}`,
	`{"request_id":18446744073709551615}`, `{"request_id":18446744073709551616}`, `{"request_id":-1}`, `{"request_id":-0}`, `{"request_id":9007199254740993}`, `{"small":4294967295}`, `{"small":4294967296}`, `{"real":1e400}`, `{"real":1e-400}`, `{"real":1}`, `{"real":-0.0}`, `{"real":"1"}`, `{"real":0.1}`, `{"real":NaN}`,
	// wrong kinds; what comes after one is still read
	`{"text":1,"number":2}`, `{"text":{},"number":2}`, `{"text":[],"number":2}`, `{"flag":1,"number":2}`, `{"flag":"true"}`, `{"list":"a","number":2}`, `{"list":["a",1,"b"],"number":2}`, `{"list":{},"number":2}`, `{"map":[],"number":2}`, `{"map":{"a":1,"b":"c"},"number":2}`, `{"inner":[],"number":2}`, `{"inner":"a","number":2}`, `{"inner":{"name":1,"count":3},"number":2}`, `{"items":[{"name":1},{"name":"b"}],"number":2}`, `{"items":{},"number":2}`,
	// raw, bytes and times
	`{"raw": { "b" : 1 , "a":[ 1.0 ] } }`, `{"raw":"\u0041"}`, `{"bytes":"AAEC"}`, `{"bytes":"+/8="}`, `{"bytes":"-_8="}`, `{"bytes":"+/8"}`, `{"bytes":"AA\nEC"}`, `{"bytes":"AAE="}`, `{"bytes":"AAF="}`, `{"bytes":""}`, `{"bytes":[1,2]}`, `{"bytes":"!"}`,
	`{"at":"2026-12-25T10:00:00Z"}`, `{"at":""}`, `{"at":1}`, `{"at":"2026-12-25"}`, `{"later":"2026-12-25T10:00:00.5+01:00"}`,
}

func TestRecordJSONRead(t *testing.T) {
	table := Create(t, "rules/json-read.tsv", "mode", "input", "value", "error", "then")
	for _, input := range documents {
		// What was read is written with Go's writer, so both sides compare text.
		// It is also given after an error, because some callers use it.
		var value sample
		err := json.Unmarshal([]byte(input), &value)
		table.Row("all", input, written(t, value), Failed(err), "")
		for _, mode := range []string{"first", "first-strict"} {
			var value sample
			decoder := json.NewDecoder(strings.NewReader(input))
			if mode == "first-strict" {
				decoder.DisallowUnknownFields()
			}
			err := decoder.Decode(&value)
			then := ""
			if err == nil {
				// The callers that refuse a second value read once more.
				var extra any
				if next := decoder.Decode(&extra); errors.Is(next, io.EOF) {
					then = "end"
				} else if next != nil {
					then = "error: " + next.Error()
				} else {
					then = "another value"
				}
			}
			table.Row(mode, input, written(t, value), Failed(err), then)
		}
	}
}

func written(t *testing.T, value sample) string {
	data, err := json.Marshal(shown(value))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Nesting is written as counts, because the documents are long.
func TestRecordJSONDepth(t *testing.T) {
	table := Create(t, "rules/json-depth.tsv", "open", "count", "middle", "close", "into", "error")
	for _, shape := range [][3]string{{"[", "", "]"}, {`{"a":`, "1", "}"}} {
		for _, count := range []int{9999, 10000, 10001} {
			input := strings.Repeat(shape[0], count) + shape[1] + strings.Repeat(shape[2], count)
			var value any
			table.Row(shape[0], strconv.Itoa(count), shape[1], shape[2], "anything", Failed(json.Unmarshal([]byte(input), &value)))
			var raw json.RawMessage
			table.Row(shape[0], strconv.Itoa(count), shape[1], shape[2], "raw", Failed(json.Unmarshal([]byte(input), &raw)))
		}
	}
}
