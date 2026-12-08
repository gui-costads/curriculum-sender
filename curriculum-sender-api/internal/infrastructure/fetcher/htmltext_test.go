package fetcher

import (
	"strings"
	"testing"
)

func TestExtractText_KeepsVisibleTextOnly(t *testing.T) {
	page := `<!doctype html>
<html>
<head><title>Vaga</title><style>body{color:red}</style><script>var x = "segredo";</script></head>
<body>
  <header>Menu do site</header>
  <nav><a href="/">Início</a></nav>
  <main>
    <h1>Desenvolvedor   Go</h1>
    <p>Empresa: Acme &amp; Cia</p>
    <ul><li>Go</li><li>PostgreSQL</li></ul>
    <noscript>Ative o JavaScript</noscript>
    <svg><text>ícone</text></svg>
  </main>
  <footer>© Acme</footer>
  <script>track()</script>
</body>
</html>`

	got, err := extractText(strings.NewReader(page))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "Desenvolvedor Go\nEmpresa: Acme & Cia\nGo\nPostgreSQL"
	if got != want {
		t.Errorf("extractText() =\n%q\nwant\n%q", got, want)
	}
}

func TestExtractText_InlineElementsDoNotBreakLines(t *testing.T) {
	got, _ := extractText(strings.NewReader(`<p>Experiência com <b>Go</b> e <a href="#">Docker</a>.</p>`))

	if want := "Experiência com Go e Docker."; got != want {
		t.Errorf("extractText() = %q, want %q", got, want)
	}
}

func TestExtractText_BrStartsNewLine(t *testing.T) {
	got, _ := extractText(strings.NewReader(`<p>Requisitos:<br>Go<br/>SQL</p>`))

	if want := "Requisitos:\nGo\nSQL"; got != want {
		t.Errorf("extractText() = %q, want %q", got, want)
	}
}
