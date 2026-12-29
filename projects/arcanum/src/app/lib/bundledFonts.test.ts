// @vitest-environment node
import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';

// Vitest runs with the package root as cwd (see vitest.config.ts).
const fontsCss = readFileSync(resolve(process.cwd(), 'src/styles/fonts.css'), 'utf8');
const faces = fontsCss.match(/@font-face\s*\{[^}]*\}/g) ?? [];

describe('bundled card title font', () => {
  it.each(['normal', 'italic'])('declares the %s face from a woff2 file in the package', (style) => {
    const face = faces.find((rule) => rule.includes(`font-style: ${style};`)) ?? '';

    expect(face).toContain("font-family: 'IM Fell English';");
    expect(face).toContain('font-weight: 400;');
    expect(face).toContain('font-display: swap;');
    const file = /url\('([^']+\.woff2)'\) format\('woff2'\);/.exec(face)?.[1] ?? '';
    expect(existsSync(resolve(process.cwd(), 'node_modules', file))).toBe(true);
  });

  it('lists no .woff fallback', () => {
    expect(fontsCss).not.toMatch(/\.woff['")]/);
  });
});
