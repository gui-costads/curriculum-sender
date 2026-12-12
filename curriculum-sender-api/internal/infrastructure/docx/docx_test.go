package docx

import (
	"archive/zip"
	"bytes"
	"errors"
	"testing"
)

const ns = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`

// buildDocx writes an in-memory .docx: a zip with the given parts. A real
// Word file has more parts (styles, relationships...), which we ignore.
func buildDocx(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestText(t *testing.T) {
	body := `<w:document ` + ns + `><w:body>
	  <w:p><w:r><w:t>Ada Lovelace</w:t></w:r></w:p>
	  <w:p><w:r><w:t xml:space="preserve">Backend </w:t></w:r><w:r><w:t>Developer</w:t></w:r></w:p>
	  <w:p/>
	  <w:p><w:r><w:t>Go</w:t></w:r><w:r><w:tab/></w:r><w:r><w:t>PostgreSQL</w:t></w:r></w:p>
	  <w:tbl><w:tr>
	    <w:tc><w:p><w:r><w:t>Acme</w:t></w:r></w:p></w:tc>
	    <w:tc><w:p><w:r><w:t>2022-01</w:t></w:r></w:p></w:tc>
	  </w:tr></w:tbl>
	  <w:p><w:r><w:t>first line</w:t><w:br/><w:t>second line</w:t></w:r></w:p>
	  <w:p><w:del><w:r><w:delText>removed in a revision</w:delText></w:r></w:del><w:r><w:t>kept</w:t></w:r></w:p>
	</w:body></w:document>`
	header := `<w:hdr ` + ns + `><w:p><w:r><w:t>ada@example.com</w:t></w:r></w:p></w:hdr>`

	got, err := Text(buildDocx(t, map[string]string{
		"word/document.xml": body,
		"word/header1.xml":  header,
		"word/styles.xml":   `<w:styles ` + ns + `><w:t>not content</w:t></w:styles>`,
	}))
	if err != nil {
		t.Fatalf("Text: %v", err)
	}
	want := "ada@example.com\n\n" +
		"Ada Lovelace\nBackend Developer\n\nGo\tPostgreSQL\nAcme\n2022-01\nfirst line\nsecond line\nkept"
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestText_Invalid(t *testing.T) {
	tests := map[string][]byte{
		"not a zip":            []byte("%PDF-1.7 this is a pdf"),
		"zip without document": buildDocx(t, map[string]string{"hello.txt": "hi"}),
		"broken XML":           buildDocx(t, map[string]string{"word/document.xml": "<w:document " + ns + "><w:p>"}),
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Text(data); !errors.Is(err, ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
		})
	}
}
