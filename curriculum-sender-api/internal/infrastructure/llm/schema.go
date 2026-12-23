package llm

import (
	"bytes"
	"encoding/json"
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

// field is one property of an object, in the order it is written.
type field struct {
	key   string
	value schema
}

func f(key string, value schema) field { return field{key, value} }

// properties encodes as a JSON object keeping the written order. A Go map
// would encode its keys sorted, and on models later than Claude 5.5 the
// answer follows the schema's order — with an array that can stop after its
// first item when each item ends in long free text. Written order lets a
// short field come last (a highlight is {text, source}), and keeps the same
// bytes on every call, so the API's schema cache still hits.
type properties []field

func (p properties) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, fl := range p {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, err := json.Marshal(fl.key)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(fl.value)
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(value)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// obj builds an object as structured outputs require it: every property
// required and no extra properties. Deriving "required" from the fields
// makes the rule hold by construction; it follows the same order.
func obj(fields ...field) schema {
	required := make([]string, len(fields))
	for i, fl := range fields {
		required[i] = fl.key
	}
	return schema{
		"type":                 "object",
		"additionalProperties": false,
		"required":             required,
		"properties":           properties(fields),
	}
}

// resumeSchema is the resume JSON schema (CLAUDE.md, same order); highlight
// is the only part that differs: plain text in a resume, {text, source}
// when tailored.
func resumeSchema(highlight schema) schema {
	return obj(
		f("name", str),
		f("headline", str),
		f("summary", str),
		f("contact", obj(
			f("email", str),
			f("phone", str),
			f("location", str),
			f("links", arr(obj(f("label", str), f("url", str)))),
		)),
		f("skills", arr(str)),
		f("experiences", arr(obj(
			f("company", str),
			f("role", str),
			f("startDate", str),
			f("endDate", schema{"anyOf": []schema{str, null}}), // null = current job
			f("highlights", arr(highlight)),
		))),
		f("projects", arr(obj(
			f("name", str),
			f("url", str),
			f("highlights", arr(highlight)),
		))),
		f("education", arr(obj(
			f("institution", str),
			f("degree", str),
			f("startDate", str),
			f("endDate", str),
		))),
		f("certifications", arr(obj(f("name", str), f("issuer", str), f("date", str)))),
		f("languages", arr(obj(f("name", str), f("level", str)))),
	)
}

// tailorSchema is the answer of Tailor: the TailoredResume plus what Claude
// read from the job in the same call.
var tailorSchema = obj(
	f("jobTitle", str),
	f("company", str),
	f("jobLanguage", str),
	f("resumeLanguage", str),
	f("resume", resumeSchema(obj(f("text", str), f("source", integer)))),
)

// draftSchema is the answer of Convert: a ResumeDraft, i.e. a plain resume.
var draftSchema = resumeSchema(str)
