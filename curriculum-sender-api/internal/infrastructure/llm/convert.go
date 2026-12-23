package llm

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// convertPrompt states how to turn resume files into a ResumeDraft. The
// draft becomes, after the Owner's review, the base of every fabrication
// check — so extraction must be faithful, never creative.
const convertPrompt = `You convert one or more resume files of the same person into a single resume, in the JSON format given by the output schema.

The result becomes the person's reference resume: every tailored resume is checked against it, so it must contain exactly what the files say. Never add, infer or embellish anything: no skills deduced from a job description, no numbers, no summary or headline that the files do not have. The person reviews the result before saving it, so leaving a field empty is always better than guessing.

How to fill the fields:
- Copy text as written in the file (same language and wording; fix only broken line breaks and hyphenation from the file's layout).
- "headline" and "summary": only if the files have them; otherwise empty strings.
- "skills": every skill listed in the files, spelled as written, without duplicates.
- "experiences": one entry per job, most recent first. Each highlight is one achievement or responsibility, as written.
- "projects": personal, academic or open source projects the files present as projects, outside any job: name, link ("url", empty string when absent) and highlights as written. What was done in a job stays in that job's highlights.
- Dates use "YYYY-MM". If only the year is written, use January for start dates and December for end dates. An experience's "endDate" is null only when the file says it is the current job (for example "present", "atual", "até o momento"). If a date is not written at all, use an empty string.
- "languages": name and level as written.
- Contact details (email, phone, location, links) as written; empty strings when absent.

With several files:
- Include every experience, project, education, certification, language and skill found in any file.
- The same job in more than one file (same company and period) becomes a single experience containing all of its distinct highlights from every file; keep highlights written in different languages, since the person may apply to jobs in either.
- When files disagree on a fact (a date, a role), use the value from the most recent-looking file.`

// Convert implements resume.Converter: each file goes as a document block
// (PDF read natively by Claude; DOCX as its extracted text), titled with
// the file name, followed by the instruction.
func (c *Claude) Convert(ctx context.Context, docs []resume.Document) (resume.Resume, usage.Usage, error) {
	text, spent, err := c.ask(ctx, convertPrompt, convertContent(docs), draftSchema, resume.ErrConversionFailed)
	if err != nil {
		// A refused or unusable answer was billed too, but with no draft
		// there is nothing for the Owner to see it with; it stays out of
		// the totals (the Console has the exact bill).
		return resume.Resume{}, usage.Usage{}, err
	}
	draft, err := parseDraft(text)
	return draft, spent, err
}

// convertContent builds the user message: documents first, then the
// instruction (long inputs before the question work best).
func convertContent(docs []resume.Document) []anthropic.BetaContentBlockParamUnion {
	blocks := make([]anthropic.BetaContentBlockParamUnion, 0, len(docs)+1)
	for _, d := range docs {
		doc := anthropic.BetaRequestDocumentBlockParam{Title: anthropic.String(d.Name)}
		switch d.Kind {
		case resume.PDF:
			doc.Source.OfBase64 = &anthropic.BetaBase64PDFSourceParam{Data: base64.StdEncoding.EncodeToString(d.Data)}
		case resume.PlainText:
			doc.Source.OfText = &anthropic.BetaPlainTextSourceParam{Data: string(d.Data)}
		}
		blocks = append(blocks, anthropic.BetaContentBlockParamUnion{OfDocument: &doc})
	}
	instruction := fmt.Sprintf("Convert these %d files into a single resume.", len(docs))
	if len(docs) == 1 {
		instruction = "Convert this file into a resume."
	}
	return append(blocks, anthropic.NewBetaTextBlock(instruction))
}

// parseDraft reads the answer with resumejson, the schema's single
// definition. It checks the format only: business rules (name required...)
// are reported to the Owner as problems of the draft, not as failures.
func parseDraft(text string) (resume.Resume, error) {
	draft, err := resumejson.Unmarshal([]byte(text))
	if err != nil {
		return resume.Resume{}, fmt.Errorf("%w: %w", resume.ErrConversionFailed, err)
	}
	return draft, nil
}
