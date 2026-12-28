import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

// Vitest runs with the package root as cwd (see vitest.config.ts).
const STYLE_DIR = resolve(process.cwd(), 'src/styles');
const read = (file: string) => readFileSync(resolve(STYLE_DIR, file), 'utf8');

/** The app's own stylesheets: beside index.css, so neither a skin nor the Tailwind entry. */
const APP_SHEET_IMPORT = /^@import '\.\/((?!tailwind\.css)[\w-]+\.css)';$/gm;

/** The app's own stylesheets as one text, in the order index.css imports them. */
export function readAppStyles(): string {
  return [...read('index.css').matchAll(APP_SHEET_IMPORT)].map(([, file]) => read(file)).join('\n');
}
