import { JobPosting } from '../api/api.models';

/** "Ação" → "acao": lower case without accents, so the Owner types either. */
const fold = (text: string) =>
  text
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase();

/**
 * Filters the job history by title, company or link. Every word of the
 * search must appear (in any order and field), ignoring case and accents.
 * Runs in the browser: GET /api/jobs already brings the whole list, and a
 * personal history stays small, so a search route would add code for
 * nothing. Keeps the list's order (most recent first).
 */
export function searchPostings(postings: readonly JobPosting[], query: string): JobPosting[] {
  const words = fold(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) {
    return [...postings];
  }
  return postings.filter((p) => {
    const text = fold(`${p.title} ${p.company} ${p.url}`);
    return words.every((w) => text.includes(w));
  });
}
