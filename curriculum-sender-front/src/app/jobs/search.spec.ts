import { JobPosting } from '../api/api.models';
import { searchPostings } from './search';

const posting = (
  title: string,
  company: string,
  url = 'https://jobs.example.com/1',
): JobPosting => ({
  id: title,
  url,
  title,
  company,
  createdAt: '2026-12-10T14:00:00Z',
});

const list = [
  posting('Desenvolvedor Back-end Java', 'Estapar'),
  posting('Engenheira de Software', 'Ação Digital'),
  posting('Go Developer', 'Acme', 'https://boards.greenhouse.io/acme/42'),
];
const titles = (found: JobPosting[]) => found.map((p) => p.title);

describe('searchPostings', () => {
  it('returns everything for an empty search', () => {
    expect(titles(searchPostings(list, '   '))).toEqual(titles(list));
  });

  it('finds by title or company, ignoring case and accents', () => {
    expect(titles(searchPostings(list, 'JAVA'))).toEqual(['Desenvolvedor Back-end Java']);
    expect(titles(searchPostings(list, 'acao'))).toEqual(['Engenheira de Software']);
    expect(titles(searchPostings(list, 'estapar'))).toEqual(['Desenvolvedor Back-end Java']);
  });

  it('finds by the site of the link', () => {
    expect(titles(searchPostings(list, 'greenhouse'))).toEqual(['Go Developer']);
  });

  it('needs every word, in any order', () => {
    expect(titles(searchPostings(list, 'java estapar'))).toEqual(['Desenvolvedor Back-end Java']);
    expect(titles(searchPostings(list, 'java acme'))).toEqual([]);
  });

  it('keeps the order of the list (most recent first)', () => {
    expect(titles(searchPostings(list, 'e'))).toEqual(titles(list));
  });
});
