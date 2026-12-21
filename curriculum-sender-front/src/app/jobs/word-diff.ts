/** A piece of a highlight's text; changed = not in the other text. */
export interface Segment {
  text: string;
  changed: boolean;
}

export interface WordDiff {
  original: Segment[]; // changed = dropped by the rewrite
  rewritten: Segment[]; // changed = added by the rewrite
}

// Words, single punctuation marks, and runs of spaces: every character of
// the text is in exactly one token, so joining the tokens gives it back.
const tokenPattern = /\s+|[\p{L}\p{N}]+|[^\s\p{L}\p{N}]/gu;

/**
 * Marks what the rewrite changed in a highlight, word by word, to speed up
 * the Owner's review of the meaning (the one thing the API cannot check).
 * Words in common are the longest common subsequence of the two texts,
 * ignoring case. With no word in common (a translation), nothing is marked:
 * a fully marked text would only be noise.
 */
export function wordDiff(original: string, rewritten: string): WordDiff {
  const a = original.match(tokenPattern) ?? [];
  const b = rewritten.match(tokenPattern) ?? [];
  const [keptA, keptB] = commonWords(a, b);
  const shared = keptA.some(Boolean);
  return {
    original: segments(a, keptA, shared),
    rewritten: segments(b, keptB, shared),
  };
}

const isSpace = (token: string) => /^\s+$/u.test(token);

/** Which tokens of a and b belong to their longest common word sequence. */
function commonWords(a: string[], b: string[]): [boolean[], boolean[]] {
  const wa = a.map((t, i) => i).filter((i) => !isSpace(a[i]));
  const wb = b.map((t, i) => i).filter((i) => !isSpace(b[i]));
  const same = (i: number, j: number) => a[wa[i]].toLowerCase() === b[wb[j]].toLowerCase();

  // lcs[i][j] = length of the common sequence of wa[i..] and wb[j..].
  const lcs = Array.from({ length: wa.length + 1 }, () => new Array<number>(wb.length + 1).fill(0));
  for (let i = wa.length - 1; i >= 0; i--) {
    for (let j = wb.length - 1; j >= 0; j--) {
      lcs[i][j] = same(i, j) ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
    }
  }

  const keptA = a.map(() => false);
  const keptB = b.map(() => false);
  for (let i = 0, j = 0; i < wa.length && j < wb.length;) {
    if (same(i, j)) {
      keptA[wa[i++]] = true;
      keptB[wb[j++]] = true;
    } else if (lcs[i + 1][j] >= lcs[i][j + 1]) {
      i++;
    } else {
      j++;
    }
  }
  return [keptA, keptB];
}

/** Tokens into segments; a space follows the word before it. */
function segments(tokens: string[], kept: boolean[], shared: boolean): Segment[] {
  const out: Segment[] = [];
  let previousChanged = false;
  tokens.forEach((text, i) => {
    const changed = shared && (isSpace(text) ? previousChanged : !kept[i]);
    previousChanged = changed;
    const last = out[out.length - 1];
    if (last && last.changed === changed) {
      last.text += text;
    } else {
      out.push({ text, changed });
    }
  });
  return out;
}
