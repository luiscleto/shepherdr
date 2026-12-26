package access

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mdp/qrterminal/v3"
	"rsc.io/qr"
)

// TestSideQR writes what the QR code of a text of each length is: the SHA-256
// of its PNG and of its lines in a terminal.
func TestSideQR(t *testing.T) {
	var out strings.Builder
	out.WriteString("text\tpng\tlines\n")
	base := "https://shepherdr.example/#trust="
	for len(base) < 367 {
		base += "Ab-_9z8Y7x6W5v4U3t2S1r0Qé"
	}
	for length := 1; length <= 367; length++ {
		text := "h" + base[1:length]
		code, err := qr.Encode(text, qr.L)
		if err != nil {
			t.Fatal(err)
		}
		var lines bytes.Buffer
		qrterminal.GenerateHalfBlock(text, qr.L, &lines)
		png, drawn := sha256.Sum256(code.PNG()), sha256.Sum256(lines.Bytes())
		fmt.Fprintf(&out, "%s\t%s\t%s\n", hex.EncodeToString([]byte(text)), hex.EncodeToString(png[:]), hex.EncodeToString(drawn[:]))
	}
	if err := os.WriteFile(os.Getenv("SIDE_OUT"), []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
