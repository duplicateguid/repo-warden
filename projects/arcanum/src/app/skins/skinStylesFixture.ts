import { readdirSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { SKINS, type SkinId } from './registry';

// Vitest runs with the package root as cwd (see vitest.config.ts).
const STYLE_DIR = resolve(process.cwd(), 'src/styles');
const read = (file: string) => readFileSync(resolve(STYLE_DIR, file), 'utf8');

const SKIN_SHEET_IMPORT = /^@import '\.\/skins\/([\w-]+\.css)';$/gm;

/** The skin a sheet belongs to: `<id>.css` or `<id>-<part>.css`, the longest id winning. */
export function skinOfSheet(file: string, ids: readonly string[] = Object.keys(SKINS)): string | undefined {
  return ids
    .filter((id) => file === `${id}.css` || file.startsWith(`${id}-`))
    .sort((a, b) => b.length - a.length)[0];
}

/** Every sheet in `skins/`, imported or not. */
export function skinSheetFiles(): string[] {
  return readdirSync(resolve(STYLE_DIR, 'skins')).filter((file) => file.endsWith('.css'));
}

/** The skin sheets index.css imports, in that order. */
export function importedSkinSheets(): string[] {
  return [...read('index.css').matchAll(SKIN_SHEET_IMPORT)].map(([, file]) => file);
}

/** All of a skin's sheets as one text, in the order index.css imports them. */
export function readSkinStyles(id: SkinId): string {
  const sheets = importedSkinSheets().filter((file) => skinOfSheet(file) === id);
  if (sheets.length === 0) throw new Error(`index.css imports no stylesheet for the skin ${id}`);
  return sheets.map((file) => read(`skins/${file}`)).join('\n');
}
