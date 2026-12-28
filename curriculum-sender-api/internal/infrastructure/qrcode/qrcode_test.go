package qrcode

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"rsc.io/qr"
)

// The path must paint exactly the squares of the code.
func TestDraw(t *testing.T) {
	const text = "otpauth://totp/Curriculum%20Sender:ada@example.com?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=Curriculum%20Sender"
	got, err := Draw(text)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := qr.Encode(text, qr.M)
	if got.Size != want.Size {
		t.Fatalf("Size = %d, want %d", got.Size, want.Size)
	}
	painted := map[[2]int]bool{}
	run := regexp.MustCompile(`M(\d+) (\d+)h(\d+)v1h-(\d+)z`)
	if rest := run.ReplaceAllString(got.Path, ""); rest != "" {
		t.Fatalf("unexpected in the path: %q", rest)
	}
	for _, m := range run.FindAllStringSubmatch(got.Path, -1) {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		w, _ := strconv.Atoi(m[3])
		if m[3] != m[4] {
			t.Fatalf("run %v does not close", m)
		}
		for i := range w {
			painted[[2]int{x + i, y}] = true
		}
	}
	for y := range want.Size {
		for x := range want.Size {
			if painted[[2]int{x, y}] != want.Black(x, y) {
				t.Fatalf("square %d,%d is wrong", x, y)
			}
		}
	}
	if _, err := Draw(strings.Repeat("x", 5000)); err == nil {
		t.Error("too long: want an error")
	}
}
