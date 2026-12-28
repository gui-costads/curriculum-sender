// Package qrcode draws QR codes as an SVG path. They are made here, never by
// a website: the text has the second factor's secret.
package qrcode

import (
	"fmt"
	"strings"

	"rsc.io/qr"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
)

// Draw implements application.DrawQR.
func Draw(text string) (application.QRCode, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return application.QRCode{}, err
	}
	var path strings.Builder
	for y := range code.Size {
		for x := 0; x < code.Size; {
			start := x
			for code.Black(x, y) { // false past the edge
				x++
			}
			if x > start { // one rectangle for each run of black squares
				fmt.Fprintf(&path, "M%d %dh%dv1h-%dz", start, y, x-start, x-start)
			}
			x++
		}
	}
	return application.QRCode{Size: code.Size, Path: path.String()}, nil
}
