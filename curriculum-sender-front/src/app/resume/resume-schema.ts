import {
  PathKind,
  SchemaPath,
  SchemaPathRules,
  applyEach,
  required,
  schema,
  validate,
} from '@angular/forms/signals';
import { httpUrl } from '../shared/safe-url';
import { EditableResume } from './editable';

const MONTH = /^\d{4}-(0[1-9]|1[0-2])$/;

/** An optional "YYYY-MM" date: empty is fine, anything else must match. */
function month<K extends PathKind>(path: SchemaPath<string, SchemaPathRules.Supported, K>) {
  validate(path, ({ value }) => {
    const v = value().trim();
    return v && !MONTH.test(v)
      ? { kind: 'month', message: 'Use o formato AAAA-MM (ex.: 2024-03).' }
      : undefined;
  });
}

/** An optional link: empty is fine, anything else must be http(s). */
function link<K extends PathKind>(path: SchemaPath<string, SchemaPathRules.Supported, K>) {
  validate(path, ({ value }) =>
    value().trim() && !httpUrl(value())
      ? { kind: 'url', message: 'Use um link http(s).' }
      : undefined,
  );
}

/**
 * The form's rules: the same as the domain's Resume.Validate, checked early
 * so the Owner sees them next to each field. The API is still the
 * authority — it validates again, and its answer is shown too.
 */
export const resumeSchema = schema<EditableResume>((r) => {
  required(r.name, { message: 'Informe seu nome.' });
  validate(r, ({ value }) =>
    value().experiences.length === 0 && value().education.length === 0
      ? { kind: 'empty', message: 'Inclua ao menos uma experiência ou formação.' }
      : undefined,
  );

  applyEach(r.contact.links, (l) => link(l.url));
  applyEach(r.experiences, (e) => {
    required(e.company, { message: 'Informe a empresa.' });
    required(e.role, { message: 'Informe o cargo.' });
    required(e.startDate, { message: 'Informe o início (AAAA-MM).' });
    month(e.startDate);
    month(e.endDate);
  });
  applyEach(r.projects, (p) => {
    required(p.name, { message: 'Informe o nome do projeto.' });
    link(p.url);
  });
  applyEach(r.education, (e) => {
    required(e.institution, { message: 'Informe a instituição.' });
    required(e.degree, { message: 'Informe o curso.' });
    month(e.startDate);
    month(e.endDate);
  });
  applyEach(r.certifications, (c) => {
    required(c.name, { message: 'Informe o nome da certificação.' });
    month(c.date);
  });
});
