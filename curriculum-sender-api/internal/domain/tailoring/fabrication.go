package tailoring

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/domainerr"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

// ErrFabrication matches every kind of Fabrication: any fact of a
// TailoredResume that does not exist in the resume it came from.
var ErrFabrication = errors.New("fabrication")

// The kinds of Fabrication. Each one also matches ErrFabrication.
var (
	ErrStructureChanged       = fabrication("structure differs from the resume")
	ErrFactChanged            = fabrication("fact differs from the resume")
	ErrHighlightWithoutSource = fabrication("highlight has no source in the resume")
	ErrNumberNotInSource      = fabrication("number not found in the source text")
	ErrSkillNotInResume       = fabrication("skill not in the resume")
)

func fabrication(msg string) error { return domainerr.New(ErrFabrication, msg) }

// DetectFabrication compares a tailored Content with the resume it was made
// from and returns every violation found (joined), or nil when the Content
// only rearranges and rewrites facts that already exist.
//
// Each message names the exact field ("experiences[0].highlights[1]: ...") so
// it can be sent back to the LLM when asking it to try again.
//
// job is the JobDescription text: free text may not bring in its links or
// technical terms that the resume does not have (see job_terms.go).
//
// What cannot be checked mechanically — whether a rewritten sentence keeps
// its meaning — is up to the prompt and to the Owner's review.
func DetectFabrication(base resume.Resume, job string, t Content, translation Translation) error {
	d := &detector{}

	d.sameText("name", base.Name, t.Name)
	if !sameContact(base.Contact, t.Contact) {
		d.add("contact", ErrFactChanged, "contact details must be copied unchanged")
	}

	baseNumbers := numbersIn(allText(base)...)
	d.numbersFrom("headline", t.Headline, baseNumbers, "the resume")
	d.numbersFrom("summary", t.Summary, baseNumbers, "the resume")

	d.checkSkills(base.Skills, t.Skills)
	d.checkLanguages(base.Languages, t.Languages)
	d.checkExperiences(base.Experiences, t.Experiences, translation)
	d.checkProjects(base.Projects, t.Projects)
	d.checkEducation(base.Education, t.Education, translation)
	d.checkCertifications(base.Certifications, t.Certifications)

	free := newFreeTextRules(base, job, translation)
	d.checkFreeText("headline", t.Headline, free, false)
	d.checkFreeText("summary", t.Summary, free, true)
	for i, e := range t.Experiences {
		for j, h := range e.Highlights {
			d.checkFreeText(fmt.Sprintf("experiences[%d].highlights[%d]", i, j), h.Text, free, true)
		}
	}
	for i, p := range t.Projects {
		for j, h := range p.Highlights {
			d.checkFreeText(fmt.Sprintf("projects[%d].highlights[%d]", i, j), h.Text, free, true)
		}
	}

	return errors.Join(d.errs...)
}

// detector accumulates violations, so every problem is reported at once.
type detector struct{ errs []error }

func (d *detector) add(path string, kind error, detail string, args ...any) {
	d.errs = append(d.errs, fmt.Errorf("%s: %w: %s", path, kind, fmt.Sprintf(detail, args...)))
}

func (d *detector) sameText(path, want, got string) {
	if want != got {
		d.add(path, ErrFactChanged, "%q must stay %q", got, want)
	}
}

// numbersFrom reports every number in text that does not appear in allowed.
func (d *detector) numbersFrom(path, text string, allowed map[string]bool, sourceName string) {
	for _, n := range numberTokens(text) {
		if !allowed[normalizeNumber(n)] {
			d.add(path, ErrNumberNotInSource, "%q is not in %s", n, sourceName)
		}
	}
}

func (d *detector) checkSkills(base, tailored []string) {
	for i, s := range tailored {
		if !slices.Contains(base, s) { // exact match: no synonyms, no case folding
			d.add(fmt.Sprintf("skills[%d]", i), ErrSkillNotInResume, "%q is not written exactly like that in the resume", s)
		}
	}
}

func (d *detector) checkLanguages(base, tailored []Language) {
	for i, l := range tailored {
		if !slices.Contains(base, l) {
			d.add(fmt.Sprintf("languages[%d]", i), ErrFactChanged, "%s (%s) is not in the resume with that level", l.Name, l.Level)
		}
	}
}

func (d *detector) checkExperiences(base []resume.Experience, tailored []Experience, tr Translation) {
	if len(base) != len(tailored) {
		d.add("experiences", ErrStructureChanged, "resume has %d experiences, tailored has %d: keep all of them, in order", len(base), len(tailored))
		return
	}
	for i, b := range base {
		t := tailored[i]
		path := fmt.Sprintf("experiences[%d]", i)
		d.sameText(path+".company", b.Company, t.Company)
		if t.Period != b.Period {
			d.add(path+".period", ErrFactChanged, "dates must stay %s to %s", b.Period.Start, b.Period.End)
		}
		if tr == SameLanguage {
			d.sameText(path+".role", b.Role, t.Role)
		}
		d.checkHighlights(path, b.Highlights, t.Highlights)
	}
}

// checkProjects: all of them stay, in order. Names and links are never
// translated: a project's name is a proper name.
func (d *detector) checkProjects(base []resume.Project, tailored []Project) {
	if len(base) != len(tailored) {
		d.add("projects", ErrStructureChanged, "resume has %d projects, tailored has %d: keep all of them, in order", len(base), len(tailored))
		return
	}
	for i, b := range base {
		t := tailored[i]
		path := fmt.Sprintf("projects[%d]", i)
		d.sameText(path+".name", b.Name, t.Name)
		d.sameText(path+".url", b.URL, t.URL)
		d.checkHighlights(path, b.Highlights, t.Highlights)
	}
}

// checkHighlights: each one points at a highlight of the same entry (an
// experience or a project) and has only that one's numbers.
func (d *detector) checkHighlights(path string, base []string, tailored []Highlight) {
	for j, h := range tailored {
		hpath := fmt.Sprintf("%s.highlights[%d]", path, j)
		if h.Source < 0 || h.Source >= len(base) {
			d.add(hpath, ErrHighlightWithoutSource, "source %d does not exist (this entry has %d highlights)", h.Source, len(base))
			continue
		}
		d.numbersFrom(hpath, h.Text, numbersIn(base[h.Source]), fmt.Sprintf("source highlight %d", h.Source))
	}
}

func (d *detector) checkEducation(base, tailored []resume.Education, tr Translation) {
	if len(base) != len(tailored) {
		d.add("education", ErrStructureChanged, "resume has %d entries, tailored has %d: keep all of them, in order", len(base), len(tailored))
		return
	}
	for i, b := range base {
		t := tailored[i]
		path := fmt.Sprintf("education[%d]", i)
		d.sameText(path+".institution", b.Institution, t.Institution)
		if t.Period != b.Period {
			d.add(path+".period", ErrFactChanged, "dates must stay %s to %s", b.Period.Start, b.Period.End)
		}
		if tr == SameLanguage {
			d.sameText(path+".degree", b.Degree, t.Degree)
		}
	}
}

func (d *detector) checkCertifications(base, tailored []resume.Certification) {
	if len(base) != len(tailored) {
		d.add("certifications", ErrStructureChanged, "resume has %d, tailored has %d: keep all of them, in order", len(base), len(tailored))
		return
	}
	for i := range base {
		if base[i] != tailored[i] { // struct of comparable fields: == compares all of them
			d.add(fmt.Sprintf("certifications[%d]", i), ErrFactChanged, "must stay %q by %q", base[i].Name, base[i].Issuer)
		}
	}
}

func sameContact(a, b resume.Contact) bool {
	return a.Email == b.Email && a.Phone == b.Phone && a.Location == b.Location &&
		slices.Equal(a.Links, b.Links)
}

// allText lists every free-text field of the resume, the only places where a
// number in the headline or summary may come from.
func allText(r resume.Resume) []string {
	texts := []string{r.Name, r.Headline, r.Summary}
	texts = append(texts, r.Skills...)
	for _, e := range r.Experiences {
		texts = append(texts, e.Company, e.Role)
		texts = append(texts, e.Highlights...)
	}
	for _, p := range r.Projects {
		texts = append(texts, p.Name)
		texts = append(texts, p.Highlights...)
	}
	for _, e := range r.Education {
		texts = append(texts, e.Institution, e.Degree)
	}
	for _, c := range r.Certifications {
		texts = append(texts, c.Name, c.Issuer)
	}
	return texts
}

// numberPattern finds numbers such as 3, 40, 99.9, 1.200 and 1,200.
var numberPattern = regexp.MustCompile(`\d+(?:[.,]\d+)*`)

func numberTokens(text string) []string { return numberPattern.FindAllString(text, -1) }

// numbersIn returns the normalized numbers found in texts, as a set.
func numbersIn(texts ...string) map[string]bool {
	set := map[string]bool{}
	for _, t := range texts {
		for _, n := range numberTokens(t) {
			set[normalizeNumber(n)] = true
		}
	}
	return set
}

// normalizeNumber drops "." and "," so the same number written in pt-BR
// ("1.200", "1,5") and in English ("1,200", "1.5") compares equal.
func normalizeNumber(n string) string {
	return strings.NewReplacer(".", "", ",", "").Replace(n)
}
