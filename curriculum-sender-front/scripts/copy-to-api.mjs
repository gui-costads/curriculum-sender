// Copies the production build into the API, which embeds it (go:embed) and
// serves it from the same origin. Run through `npm run build:api`.
// Only touches curriculum-sender-api/internal/interfaces/web/dist, and keeps
// its .gitkeep (the one file git tracks there).
import { cpSync, existsSync, readdirSync, rmSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const front = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const from = join(front, 'dist', 'curriculum-sender-front', 'browser');
const to = resolve(front, '..', 'curriculum-sender-api', 'internal', 'interfaces', 'web', 'dist');

if (!existsSync(join(from, 'index.html'))) {
  throw new Error(`no build in ${from}: run ng build first`);
}
if (!existsSync(join(to, '.gitkeep'))) {
  throw new Error(`${to} is not the API's web/dist folder (no .gitkeep): nothing copied`);
}

// The previous build goes first: its chunks have other hashed names.
for (const entry of readdirSync(to)) {
  if (entry !== '.gitkeep') {
    rmSync(join(to, entry), { recursive: true });
  }
}
cpSync(from, to, { recursive: true });
console.log(`front copied to ${to} — now build or run the API`);
