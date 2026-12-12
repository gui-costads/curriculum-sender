package llm

import (
	"maps"
	"slices"
)

// JSON Schemas sent as output_config.format (structured outputs): the API
// guarantees the answer matches them. They are built in Go, not written as
// JSON text, so the resume schema is described once (resumeSchema) and
// shared by the TailoredResume answer and the ResumeDraft answer.
//
// It mirrors resumejson — if one changes, the other must too (the parse
// tests decode schema-shaped answers with resumejson).

type schema = map[string]any // an alias: just a shorter name for the same type

var (
	str     = schema{"type": "string"}
	integer = schema{"type": "integer"}
	null    = schema{"type": "null"}
)

func arr(items schema) schema { return schema{"type": "array", "items": items} }

// obj builds an object as structured outputs require it: every property
// required and no extra properties. Deriving "required" from the properties
// makes the rule hold by construction.
func obj(props schema) schema {
	return schema{
		"type":                 "object",
		"additionalProperties": false,
		"required":             slices.Sorted(maps.Keys(props)), // sorted: same bytes every call, so the API's schema cache hits
		"properties":           props,
	}
}

// resumeSchema is the resume JSON schema (CLAUDE.md); highlight is the only
// part that differs: plain text in a resume, {text, source} when tailored.
func resumeSchema(highlight schema) schema {
	return obj(schema{
		"name":     str,
		"headline": str,
		"summary":  str,
		"contact": obj(schema{
			"email":    str,
			"phone":    str,
			"location": str,
			"links":    arr(obj(schema{"label": str, "url": str})),
		}),
		"skills": arr(str),
		"experiences": arr(obj(schema{
			"company":    str,
			"role":       str,
			"startDate":  str,
			"endDate":    schema{"anyOf": []schema{str, null}}, // null = current job
			"highlights": arr(highlight),
		})),
		"education": arr(obj(schema{
			"institution": str,
			"degree":      str,
			"startDate":   str,
			"endDate":     str,
		})),
		"certifications": arr(obj(schema{"name": str, "issuer": str, "date": str})),
		"languages":      arr(obj(schema{"name": str, "level": str})),
	})
}

// tailorSchema is the answer of Tailor: the TailoredResume plus what Claude
// read from the job in the same call.
var tailorSchema = obj(schema{
	"jobTitle":       str,
	"company":        str,
	"jobLanguage":    str,
	"resumeLanguage": str,
	"resume":         resumeSchema(obj(schema{"text": str, "source": integer})),
})

// draftSchema is the answer of Convert: a ResumeDraft, i.e. a plain resume.
var draftSchema = resumeSchema(str)
