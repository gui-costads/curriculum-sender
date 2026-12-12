// Package docx extracts the text of a Word (.docx) file with the standard
// library only: a .docx is a zip of XML parts, and the text lives in
// word/document.xml (plus headers and footers) inside <w:t> elements.
//
// Formatting is dropped; paragraphs become lines. The text then goes to
// Claude, which turns it into a ResumeDraft.
package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

// ErrInvalid means the bytes are not a readable .docx.
var ErrInvalid = errors.New("not a readable .docx file")

// maxPartBytes caps each XML part after decompression: a tiny zip can expand
// to gigabytes (a "zip bomb"). A resume's document.xml is far below this.
const maxPartBytes = 20 << 20

// wordNS is the namespace of WordprocessingML elements (the "w:" prefix).
const wordNS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

// Text returns the document's text: headers first (resumes often put name
// and contact there), then the body, then footers, separated by a blank line.
func Text(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	var body *zip.File
	var headers, footers []*zip.File
	for _, f := range zr.File {
		name := f.Name
		switch {
		case name == "word/document.xml":
			body = f
		case path.Dir(name) == "word" && strings.HasPrefix(path.Base(name), "header") && strings.HasSuffix(name, ".xml"):
			headers = append(headers, f)
		case path.Dir(name) == "word" && strings.HasPrefix(path.Base(name), "footer") && strings.HasSuffix(name, ".xml"):
			footers = append(footers, f)
		}
	}
	if body == nil {
		return "", fmt.Errorf("%w: word/document.xml is missing", ErrInvalid)
	}
	byName := func(a, b *zip.File) int { return strings.Compare(a.Name, b.Name) }
	slices.SortFunc(headers, byName)
	slices.SortFunc(footers, byName)

	var parts []string
	for _, f := range slices.Concat(headers, []*zip.File{body}, footers) {
		text, err := partText(f)
		if err != nil {
			return "", fmt.Errorf("%w: %s: %v", ErrInvalid, f.Name, err)
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

// partText walks one XML part token by token (no tree in memory).
func partText(f *zip.File) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	dec := xml.NewDecoder(io.LimitReader(rc, maxPartBytes))
	var b strings.Builder
	inText := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err // includes a part cut off by the size limit
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Space != wordNS {
				continue
			}
			switch t.Name.Local {
			case "t": // visible text; deleted revisions use <w:delText> and are skipped
				inText = true
			case "tab":
				b.WriteByte('\t')
			case "br", "cr":
				b.WriteByte('\n')
			}
		case xml.EndElement:
			if t.Name.Space != wordNS {
				continue
			}
			switch t.Name.Local {
			case "t":
				inText = false
			case "p": // end of paragraph
				b.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	}
	return tidy(b.String()), nil
}

// tidy keeps at most one blank line in a row and trims the ends.
func tidy(s string) string {
	var out []string
	blank := 0
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) == "" {
			blank++
			if blank > 1 {
				continue
			}
			line = ""
		} else {
			blank = 0
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
