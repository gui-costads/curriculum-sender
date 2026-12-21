import { Segment, wordDiff } from './word-diff';

/** "a [b c] d" — changed segments in brackets, to read the tests at a glance. */
const show = (segments: Segment[]) =>
  segments.map((s) => (s.changed ? `[${s.text}]` : s.text)).join('');

describe('wordDiff', () => {
  it('marks the words the rewrite added, and the ones it dropped', () => {
    const d = wordDiff('Built the API in Go', 'Built the payment API in Go');

    expect(show(d.rewritten)).toBe('Built the [payment ]API in Go');
    expect(show(d.original)).toBe('Built the API in Go');
  });

  it('shows dropped words in the original', () => {
    const d = wordDiff('Reduced report time by 40% with SQL views', 'Reduced report time by 40%');

    expect(show(d.original)).toBe('Reduced report time by 40% [with SQL views]');
    expect(show(d.rewritten)).toBe('Reduced report time by 40%');
  });

  // A space goes with the word before it, so a run of changes is one mark.
  it('joins neighbouring changed words into one mark', () => {
    const d = wordDiff('Led a team', 'Led a small remote team');

    expect(show(d.rewritten)).toBe('Led a [small remote ]team');
  });

  it('ignores case and treats punctuation as its own token', () => {
    const d = wordDiff('built APIs, with Go', 'Built APIs with Go.');

    expect(show(d.rewritten)).toBe('Built APIs with Go[.]');
    expect(show(d.original)).toBe('built APIs[, ]with Go');
  });

  it('marks nothing when the texts share no word (a translation)', () => {
    const d = wordDiff('Construí a API', 'Built the service');

    expect(show(d.rewritten)).toBe('Built the service');
    expect(show(d.original)).toBe('Construí a API');
  });

  it('keeps every character of both texts', () => {
    const d = wordDiff('  Built   the API ', 'Built a new API!');

    expect(d.original.map((s) => s.text).join('')).toBe('  Built   the API ');
    expect(d.rewritten.map((s) => s.text).join('')).toBe('Built a new API!');
  });
});
