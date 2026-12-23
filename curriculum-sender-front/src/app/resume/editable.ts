import { Experience, Resume } from '../api/api.models';

/**
 * The resume as the form edits it. Same shape as Resume, except that an
 * experience's endDate is always text: '' means current job (the API's
 * null), because a form field cannot hold null.
 */
export type EditableExperience = Omit<Experience, 'endDate'> & { endDate: string };
export type EditableResume = Omit<Resume, 'experiences'> & { experiences: EditableExperience[] };

export function emptyResume(): EditableResume {
  return {
    name: '',
    headline: '',
    summary: '',
    contact: { email: '', phone: '', location: '', links: [] },
    skills: [],
    experiences: [],
    projects: [],
    education: [],
    certifications: [],
    languages: [],
  };
}

/** A deep copy for the form: editing it never touches the loaded resume. */
export function toEditable(resume: Resume): EditableResume {
  const copy = structuredClone(resume);
  return {
    ...copy,
    experiences: copy.experiences.map((e) => ({ ...e, endDate: e.endDate ?? '' })),
  };
}

const notBlank = (s: string) => s !== '';

/**
 * Back to the API's shape: text trimmed, blank list items dropped (an empty
 * highlight would become a "fact" the tailoring could use), '' end date →
 * null (current job).
 */
export function fromEditable(r: EditableResume): Resume {
  const t = (s: string) => s.trim();
  return {
    name: t(r.name),
    headline: t(r.headline),
    summary: t(r.summary),
    contact: {
      email: t(r.contact.email),
      phone: t(r.contact.phone),
      location: t(r.contact.location),
      links: r.contact.links
        .map((l) => ({ label: t(l.label), url: t(l.url) }))
        .filter((l) => l.label !== '' || l.url !== ''),
    },
    skills: r.skills.map(t).filter(notBlank),
    experiences: r.experiences.map((e) => ({
      company: t(e.company),
      role: t(e.role),
      startDate: t(e.startDate),
      endDate: t(e.endDate) || null,
      highlights: e.highlights.map(t).filter(notBlank),
    })),
    projects: r.projects.map((p) => ({
      name: t(p.name),
      url: t(p.url),
      highlights: p.highlights.map(t).filter(notBlank),
    })),
    education: r.education.map((e) => ({
      institution: t(e.institution),
      degree: t(e.degree),
      startDate: t(e.startDate),
      endDate: t(e.endDate),
    })),
    certifications: r.certifications.map((c) => ({
      name: t(c.name),
      issuer: t(c.issuer),
      date: t(c.date),
    })),
    languages: r.languages.map((l) => ({ name: t(l.name), level: t(l.level) })),
  };
}

/**
 * Whether saving `a` would store the same resume as `b`: both go through
 * fromEditable first, so spaces around text and blank items (which saving
 * drops) are not differences.
 */
export function sameResume(a: EditableResume, b: EditableResume): boolean {
  return JSON.stringify(fromEditable(a)) === JSON.stringify(fromEditable(b));
}
