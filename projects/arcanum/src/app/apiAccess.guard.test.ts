// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { relative, sep } from 'node:path';
import { collectSources, stripComments } from '../testing/jsxScan';

/**
 * REST calls go through `src/app/api`, so that a view names what it wants and
 * the URL, the token and the response type are written once. The WebSocket
 * clients are not REST calls and are not looked for.
 */

const ROOT = process.cwd();
const APP = 'src/app';
const API_DIR = `${APP}/api/`;

/** The files outside the API folder that may call, each with its reason. */
const EXEMPT: ReadonlyArray<readonly [string, string]> = [
  [`${APP}/lib/authToken.ts`, 'defines fetchWithAuth'],
  [`${APP}/lib/command-stream.ts`, 'streams /api/command/run'],
];

/** `fetch(` or `fetchWithAuth(`, bare or on the global object, but not another object's method. */
const CALL = /(?:\b(?:window|globalThis|self)\s*\??\.\s*|(?<![\w$.]))fetch(?:WithAuth)?\s*(?:\?\.)?\(/;

const calls = (source: string) => CALL.test(stripComments(source));

const read = (file: string) => readFileSync(file, 'utf8');

describe('API access', () => {
  it.each([
    "fetch('/api/repos')",
    'await fetchWithAuth(url, init)',
    'window.fetch(url)',
    'globalThis?.fetch(url)',
    'const r = fetch (url);',
    'return fetch?.(url);',
  ])('flags %s', (source) => {
    expect(calls(source)).toBe(true);
  });

  it.each([
    "import { fetchWithAuth } from './authToken';",
    'refetch()',
    'fetchRepos()',
    'cache.fetch(key)',
    '// fetch(url) is what this replaced',
    '/* fetch(url) */',
    "const LABEL = 'Sync: fetch, rebase & push';",
  ])('allows %s', (source) => {
    expect(calls(source)).toBe(false);
  });

  it('finds no call outside the API folder', () => {
    const exempt = new Set(EXEMPT.map(([file]) => file));
    const offenders = collectSources(APP)
      .map((file) => relative(ROOT, file).split(sep).join('/'))
      .filter((file) => !file.startsWith(API_DIR) && !exempt.has(file))
      .filter((file) => calls(read(file)));
    expect(offenders).toEqual([]);
  });

  it.each(EXEMPT)('still needs the exemption of %s', (file) => {
    expect(calls(read(file))).toBe(true);
  });
});
