import { describe, expect, it } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative, resolve } from 'node:path';
import { DEFAULT_THEME_ID, THEMES, applyThemeToDOM } from './themes';
import { DEFAULT_APPEARANCE, applyAppearanceToDOM } from './fonts';

/**
 * Token-coverage guard.
 *
 * PRODUCT.md principle 5 — "nothing hard-codes a color" — is only half a
 * contract: a component can compose from `--arc-*` faithfully and still render
 * off-brand if the token it names is never emitted. `var(--arc-typo)` does not
 * throw, it silently resolves to nothing (or to a hex fallback someone pasted in
 * to make the miss invisible), so a rename in `themes.ts`, `fonts.ts` or
 * `styles/theme.css` can quietly strand every call site referencing the old name.
 *
 * This walks the real component sources, collects every `var(--arc-…)`
 * reference, and checks each one against the tokens the theme system actually
 * emits — read back off the DOM after the appliers run, rather than from a
 * hand-copied list, so the assertion tracks the appliers instead of drifting
 * from them. Rename `--arc-accent-red` to `--arc-accent-crimson` and every
 * component still asking for the old name fails here.
 */

// Vitest runs with the package root as cwd (see vite.config.ts).
const ROOT = process.cwd();
const SOURCE_ROOTS = ['src/app', 'packages/ui/src', 'packages/utils/src'];
const STYLE_DIR = resolve(ROOT, 'src/styles');

/** `var(--arc-foo)` / `var(--arc-foo, fallback)` — how components consume a token. */
const VAR_REFERENCE = /var\(\s*(--arc-[a-z0-9-]*[a-z0-9])\s*[,)]/g;
/** `--arc-foo: value` — how a stylesheet declares one. */
const CSS_DECLARATION = /(--arc-[a-z0-9-]*[a-z0-9])\s*:/g;

/** TypeScript sources, without the tests. */
const SOURCE_FILE = /(?<!\.(test|spec))\.tsx?$/;

function walk(dir: string, match = SOURCE_FILE, out: string[] = []): string[] {
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) {
      walk(full, match, out);
    } else if (match.test(entry)) {
      out.push(full);
    }
  }
  return out;
}

function matchAll(source: string, pattern: RegExp): string[] {
  return [...source.matchAll(new RegExp(pattern))].map((m) => m[1]);
}

/** Every token the runtime appliers set on `<html>`, read back from the DOM. */
function appliedTokens(): Set<string> {
  document.documentElement.removeAttribute('style');
  applyThemeToDOM(THEMES[DEFAULT_THEME_ID]);
  applyAppearanceToDOM(DEFAULT_APPEARANCE);
  const style = document.documentElement.style;
  const names = new Set<string>();
  for (let i = 0; i < style.length; i += 1) {
    const name = style.item(i);
    if (name.startsWith('--arc-')) names.add(name);
  }
  return names;
}

/** Every token declared statically in the shipped stylesheets. */
function declaredTokens(): Set<string> {
  const names = new Set<string>();
  for (const file of walk(STYLE_DIR, /\.css$/)) {
    for (const name of matchAll(readFileSync(file, 'utf8'), CSS_DECLARATION)) {
      names.add(name);
    }
  }
  return names;
}

const emitted = new Set([...appliedTokens(), ...declaredTokens()]);

const references = SOURCE_ROOTS.flatMap((dir) => walk(resolve(ROOT, dir))).flatMap((file) =>
  [...new Set(matchAll(readFileSync(file, 'utf8'), VAR_REFERENCE))].map((token) => ({
    file: relative(ROOT, file),
    token,
  })),
);

describe('theme token coverage', () => {
  it('emits the colour ramp the appliers are responsible for', () => {
    expect(emitted.has('--arc-accent-red')).toBe(true);
    expect(emitted.has('--arc-text-muted')).toBe(true);
    expect(emitted.size).toBeGreaterThan(20);
  });

  it('finds component sources that consume tokens', () => {
    expect(references.length).toBeGreaterThan(100);
  });

  it('every referenced --arc-* token is emitted by the theme system', () => {
    const missing = references.filter(({ token }) => !emitted.has(token));
    expect(missing).toEqual([]);
  });

  it.each([...emitted].sort())('%s is a well-formed custom property name', (token) => {
    expect(token).toMatch(/^--arc-[a-z0-9]+(?:-[a-z0-9]+)*$/);
  });
});

/**
 * The companion rule: a `var(--arc-x, #hex)` fallback turns a missing token into
 * an off-brand colour instead of a visible failure, which is exactly the drift
 * the coverage check above exists to prevent. Colour tokens therefore carry no
 * literal fallback. Font stacks are exempt — a font fallback list is the
 * mechanism CSS intends, not a masked bug.
 */
const HEX_FALLBACK = /var\(\s*--arc-[a-z0-9-]+\s*,\s*#[0-9a-fA-F]{3,8}\s*\)/g;

/**
 * Deliberately empty, so the guard is total: no source file may paper over a
 * missing colour token with a hex. Adding an entry here should require the same
 * justification as any other suppression.
 */
const HEX_FALLBACK_EXCEPTIONS = new Set<string>();

describe('theme token fallbacks', () => {
  const offenders = SOURCE_ROOTS.flatMap((dir) => walk(resolve(ROOT, dir)))
    .map((file) => ({ file: relative(ROOT, file), source: readFileSync(file, 'utf8') }))
    .filter(({ source }) => new RegExp(HEX_FALLBACK).test(source))
    .map(({ file }) => file)
    .filter((file) => !HEX_FALLBACK_EXCEPTIONS.has(file));

  it('no component papers over a missing colour token with a hex fallback', () => {
    expect(offenders).toEqual([]);
  });

});
