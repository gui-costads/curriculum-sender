import { httpUrl } from './safe-url';

// Links come from data (a job URL, the resume's contact links). Only web
// links become clickable; anything else (javascript:, data:, file:...) is
// shown as plain text, never as a link.
describe('httpUrl', () => {
  it.each([
    ['https://example.com/job?id=1', 'https://example.com/job?id=1'],
    ['http://example.com', 'http://example.com/'],
    ['  HTTPS://Example.com/x  ', 'https://example.com/x'],
  ])('accepts %s', (input, want) => {
    expect(httpUrl(input)).toBe(want);
  });

  it.each([
    'javascript:alert(1)',
    'JaVaScRiPt:alert(1)',
    ' javascript:alert(1)',
    'data:text/html,<script>alert(1)</script>',
    'file:///etc/passwd',
    '//evil.example/x',
    '/relative/path',
    'not a url',
    '',
  ])('refuses %s', (input) => {
    expect(httpUrl(input)).toBeNull();
  });
});
