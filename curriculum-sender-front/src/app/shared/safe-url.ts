/**
 * Returns the URL normalized if it is an absolute http(s) link, or null.
 *
 * Angular already neutralizes "javascript:" in [href] (it prefixes it with
 * "unsafe:"), but our rule is stricter: only web links are rendered as
 * links at all; anything else is shown as text. Parsing with URL (instead of
 * only checking the text) normalizes case and whitespace tricks.
 */
export function httpUrl(value: string): string | null {
  const text = value.trim();
  if (!/^https?:\/\//i.test(text)) {
    return null; // also rules out relative and protocol-relative ("//host") links
  }
  try {
    const url = new URL(text);
    return url.protocol === 'http:' || url.protocol === 'https:' ? url.href : null;
  } catch {
    return null;
  }
}
