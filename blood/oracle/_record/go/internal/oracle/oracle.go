// Package oracle writes recorded samples. It exists only while recording: the
// record script lays it over internal/oracle, so the product never holds it.
package oracle

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// File is one table of samples: a header line, then one line a sample.
type File struct {
	t    *testing.T
	file *os.File
	out  *bufio.Writer
	want int
}

// Create starts a table in the folder $ORACLE_OUT. Without it the test is
// skipped, so nothing is recorded by accident.
func Create(t *testing.T, name string, columns ...string) *File {
	t.Helper()
	dir := os.Getenv("ORACLE_OUT")
	if dir == "" {
		t.Skip("ORACLE_OUT isn't set")
	}
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	table := &File{t: t, file: file, out: bufio.NewWriter(file), want: len(columns)}
	table.Row(columns...)
	t.Cleanup(func() {
		if err := table.out.Flush(); err != nil {
			t.Error(err)
		}
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	return table
}

// Row writes one sample, each field through Escape.
func (f *File) Row(fields ...string) {
	f.t.Helper()
	if len(fields) != f.want {
		f.t.Fatalf("%d fields, want %d", len(fields), f.want)
	}
	for index, field := range fields {
		if index > 0 {
			f.out.WriteByte('\t')
		}
		f.out.WriteString(Escape(field))
	}
	f.out.WriteByte('\n')
}

// Escape writes printable ASCII as it is, a backslash as two, and every other
// byte as \xNN with lower-case hex digits.
func Escape(value string) string {
	const digits = "0123456789abcdef"
	var out strings.Builder
	for index := range len(value) {
		switch b := value[index]; {
		case b == '\\':
			out.WriteString(`\\`)
		case b >= 0x20 && b < 0x7f:
			out.WriteByte(b)
		default:
			out.WriteString(`\x`)
			out.WriteByte(digits[b>>4])
			out.WriteByte(digits[b&15])
		}
	}
	return out.String()
}

// Failed is an error's text, or empty.
func Failed(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Port gives the port that many after ORACLE_PORT, or after 13140 without one.
func Port(after int) string {
	first := 13140
	if text := os.Getenv("ORACLE_PORT"); text != "" {
		var err error
		if first, err = strconv.Atoi(text); err != nil {
			panic("ORACLE_PORT isn't a number: " + text)
		}
	}
	return strconv.Itoa(first + after)
}
