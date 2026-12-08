// Package llm implements the tailoring.Tailor port (ResumeTailor) with Claude.
//
// prompt.go holds the pure parts — prompt, output schema and parsing — so
// they are unit-tested without any HTTP. tailor.go only makes the call.
package llm

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// systemPrompt states the task and the "never fabricate" rules (CLAUDE.md).
// The prompt is the first barrier; tailoring.DetectFabrication is the one
// that is enforced, so a rule here never replaces a check in the domain.
const systemPrompt = `You tailor a person's resume for one job posting.

You receive the person's resume as JSON inside <resume> and the job posting text inside <job_description>. Answer with the tailored resume in the same schema, plus the job title, the company and the languages, as specified by the output format.

The tailored resume may only contain what the person wrote in their resume. The person will send it to employers, so a single invented fact can cost them the job or their credibility. A check compares your answer with the original and rejects any answer that breaks these rules:

You may:
- rewrite "headline" and "summary" to emphasise what matters for this job;
- reorder "skills" and leave out the ones that do not matter for the job;
- reorder and reword each experience's highlights, and leave out highlights that do not matter for the job.

You may not:
- add an experience, company, role, date, education, certification, language or skill that is not in the resume;
- remove an experience, education or certification, or change their order;
- change company, institution, dates or certification names; role and degree stay identical unless the job is written in another language than the resume, in which case they may only be translated;
- change name or contact details, or raise a language level;
- write a number, percentage, amount or period of time that is not in the original text: a highlight may only use numbers from the highlight it rewrites, and headline and summary only numbers written somewhere in the resume. Do not compute years of experience.

Rules for the fields:
- "skills": each skill must be written exactly as in the resume (same spelling, no synonyms, no translation).
- Each highlight is {"text", "source"}: "source" is the zero-based index of the original highlight it rewrites, in the same experience. Every highlight needs a source.
- Write the tailored resume in the language of the job description, translating the resume's content when needed without adding facts.
- "jobTitle" and "company": as written in the job description; empty string when it does not say.
- "jobLanguage" and "resumeLanguage": ISO 639-1 codes (for example "pt", "en") of the job description and of the resume.
- Dates use "YYYY-MM"; an experience's "endDate" is null when it is the current job, exactly as in the resume.`

// userMessage puts the resume (in the project's JSON schema, so highlight
// indexes are the ones "source" refers to), the job and, on a new attempt,
// the violations found in the previous answer.
func userMessage(req tailoring.Request) (string, error) {
	resumeJSON, err := resumejson.Marshal(req.Resume)
	if err != nil {
		return "", fmt.Errorf("encoding the resume: %w", err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<resume>\n%s\n</resume>\n\n", resumeJSON)
	fmt.Fprintf(&b, "<job_description>\n%s\n</job_description>\n", req.Job)
	if req.Violations != nil {
		fmt.Fprintf(&b, "\n<violations>\nYour previous answer was rejected because it contained facts that are not in the resume. Fix every item below and answer again:\n%s\n</violations>\n", req.Violations)
	}
	return b.String(), nil
}

// output is the envelope Claude answers with (see outputSchema).
type output struct {
	JobTitle       string          `json:"jobTitle"`
	Company        string          `json:"company"`
	JobLanguage    string          `json:"jobLanguage"`
	ResumeLanguage string          `json:"resumeLanguage"`
	Resume         json.RawMessage `json:"resume"` // decoded by resumejson, the schema's single definition
}

// parseOutput turns Claude's answer into a tailoring.Result. It checks the
// format only; whether the content is fabricated is the domain's job.
func parseOutput(text string) (tailoring.Result, error) {
	var out output
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return tailoring.Result{}, fmt.Errorf("%w: answer is not valid JSON: %w", tailoring.ErrTailorFailed, err)
	}
	content, err := resumejson.UnmarshalTailored(out.Resume)
	if err != nil {
		return tailoring.Result{}, fmt.Errorf("%w: %w", tailoring.ErrTailorFailed, err)
	}
	return tailoring.Result{
		Content:        content,
		JobTitle:       out.JobTitle,
		Company:        out.Company,
		JobLanguage:    out.JobLanguage,
		ResumeLanguage: out.ResumeLanguage,
	}, nil
}

// outputSchema is the JSON Schema sent as output_config.format (structured
// outputs): the API guarantees the answer matches it. It mirrors the
// TailoredResume JSON of resumejson — if one changes, the other must too
// (TestParseOutput decodes a schema-shaped answer with resumejson).
const outputSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["jobTitle", "company", "jobLanguage", "resumeLanguage", "resume"],
  "properties": {
    "jobTitle": {"type": "string"},
    "company": {"type": "string"},
    "jobLanguage": {"type": "string"},
    "resumeLanguage": {"type": "string"},
    "resume": {
      "type": "object",
      "additionalProperties": false,
      "required": ["name", "headline", "summary", "contact", "skills", "experiences", "education", "certifications", "languages"],
      "properties": {
        "name": {"type": "string"},
        "headline": {"type": "string"},
        "summary": {"type": "string"},
        "contact": {
          "type": "object",
          "additionalProperties": false,
          "required": ["email", "phone", "location", "links"],
          "properties": {
            "email": {"type": "string"},
            "phone": {"type": "string"},
            "location": {"type": "string"},
            "links": {
              "type": "array",
              "items": {
                "type": "object",
                "additionalProperties": false,
                "required": ["label", "url"],
                "properties": {"label": {"type": "string"}, "url": {"type": "string"}}
              }
            }
          }
        },
        "skills": {"type": "array", "items": {"type": "string"}},
        "experiences": {
          "type": "array",
          "items": {
            "type": "object",
            "additionalProperties": false,
            "required": ["company", "role", "startDate", "endDate", "highlights"],
            "properties": {
              "company": {"type": "string"},
              "role": {"type": "string"},
              "startDate": {"type": "string"},
              "endDate": {"anyOf": [{"type": "string"}, {"type": "null"}]},
              "highlights": {
                "type": "array",
                "items": {
                  "type": "object",
                  "additionalProperties": false,
                  "required": ["text", "source"],
                  "properties": {"text": {"type": "string"}, "source": {"type": "integer"}}
                }
              }
            }
          }
        },
        "education": {
          "type": "array",
          "items": {
            "type": "object",
            "additionalProperties": false,
            "required": ["institution", "degree", "startDate", "endDate"],
            "properties": {
              "institution": {"type": "string"},
              "degree": {"type": "string"},
              "startDate": {"type": "string"},
              "endDate": {"type": "string"}
            }
          }
        },
        "certifications": {
          "type": "array",
          "items": {
            "type": "object",
            "additionalProperties": false,
            "required": ["name", "issuer", "date"],
            "properties": {"name": {"type": "string"}, "issuer": {"type": "string"}, "date": {"type": "string"}}
          }
        },
        "languages": {
          "type": "array",
          "items": {
            "type": "object",
            "additionalProperties": false,
            "required": ["name", "level"],
            "properties": {"name": {"type": "string"}, "level": {"type": "string"}}
          }
        }
      }
    }
  }
}`
