import { Experience, Resume, TailoredContent, TailoredHighlight } from '../api/api.models';

export interface ComparedHighlight {
  text: string;
  /** The base resume's highlight it was rewritten from, or null if unknown. */
  original: string | null;
}

export interface ComparedExperience {
  experience: Experience<TailoredHighlight>;
  highlights: ComparedHighlight[];
}

/**
 * Puts each rewritten highlight next to its source, so the Owner can check
 * that the meaning was kept (the one thing the API cannot check). Experiences
 * match by position: the fabrication check guarantees the tailored resume
 * keeps the base's experiences, in the same order.
 */
export function compareExperiences(
  tailored: TailoredContent,
  original: Resume | undefined,
): ComparedExperience[] {
  return tailored.experiences.map((experience, i) => ({
    experience,
    highlights: experience.highlights.map((h) => ({
      text: h.text,
      original: original?.experiences[i]?.highlights[h.source] ?? null,
    })),
  }));
}

/** "2022-01", null → "01/2022 – atual" (null end = current job). */
export function period(start: string, end: string | null): string {
  const month = (ym: string) => (ym ? `${ym.slice(5, 7)}/${ym.slice(0, 4)}` : '');
  if (end === null) {
    return `${month(start)} – atual`;
  }
  return [month(start), month(end)].filter(Boolean).join(' – ');
}
