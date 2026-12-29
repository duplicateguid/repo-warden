// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { relative } from 'node:path';
import { collectSources, glyphTags, jsxElementAt, rendersWords, stripComments } from '../../testing/jsxScan';

/**
 * Drift guard: no element may paint a label in the same accent that tints its own
 * background, and none may paint accent ink onto `--arc-bg-hover`.
 *
 * `controls.contrast.test.ts` proves that the classes in `lib/controls.ts` are
 * legible, not that anyone uses them, so this reads the component sources. It fails
 * on a class string that pairs accent ink with an alpha tint of the same accent, at
 * rest or on hover. Lifting the accent does not help, since that raises the ink and
 * its background together: use `accentAction` or `accentBadge` (ADR 025).
 */

// Vitest runs with the package root as cwd (see vite.config.ts).
const ROOT = process.cwd();

/**
 * Scanned app-wide, so that shared components are not missed.
 */
const SOURCE_ROOTS = ['src/app', 'packages/ui/src', 'packages/utils/src'];

/**
 * String literals, after healing concatenation seams.
 *
 * A class string is routinely assembled as `'…a…' + '…b…'` across lines to stay
 * inside the line limit, which would let a pairing hide by straddling the `+`.
 * Collapsing the seams first means the guard sees the string the browser sees.
 */
const CONCAT_SEAM = /(['"`])\s*\+\s*(['"`])/g;
/** Blanked, not removed, so a literal's index still points into the real source. */
const healSeams = (src: string) => src.replace(CONCAT_SEAM, (m) => ' '.repeat(m.length));
const STRING_LITERAL = /'(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*"|`(?:[^`\\]|\\.)*`/g;

/** `text-[var(--arc-accent-purple)]` → captures `purple`. */
const ACCENT_INK = /text-\[var\(--arc-accent-([a-z]+)\)\]/g;
/** `bg-[var(--arc-accent-purple)]/20`, with or without a `hover:` prefix. */
const accentAlphaTint = (accent: string) =>
  new RegExp(`(?:hover:|focus:|active:|group-hover:)?bg-\\[var\\(--arc-accent-${accent}\\)\\]/\\d+`);

/**
 * The second shape: accent ink declared together with a `--arc-bg-hover`
 * background, as in `hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-accent-cyan)]`.
 * That background is neutral, so the same-accent rule cannot see it, and it is the
 * one surface on which accents do not reach 4.5:1.
 */
const BG_HOVER_SURFACE = /(?:hover:|focus:|active:|group-hover:)?bg-\[var\(--arc-bg-hover\)\]/;

interface Offence {
  file: string;
  accent: string;
  literal: string;
  /** Which backdrop the ink was found sitting on, for the failure message. */
  because: string;
}

/**
 * Does the class string at `index` decorate an element that renders *words*?
 *
 * An icon owes WCAG 1.4.11's 3:1, which the accents clear, so icon-only sites are
 * no offence. `rendersWords` decides it from the element's content rather than from
 * a list, and takes anything that it cannot identify as a graphic for words. So is
 * a class string that is not on a JSX element, such as a shared `const`: the guard
 * cannot see where it lands.
 */
function decoratesWords(src: string, index: number, glyphs: Set<string>): boolean {
  const element = jsxElementAt(src, index);
  if (!element) return true;
  // Self-closing: there is no content to read, so the tag is the only evidence. Only a
  // real lucide import is a glyph; any other component is assumed to paint words, which
  // is what caught `<QuickActionButton label="Sync" className="…cyan tint…" />`.
  if (element.inner === '') return !glyphs.has(element.tag);
  return rendersWords(element.inner);
}

function offencesIn(file: string): Offence[] {
  const healed = healSeams(stripComments(readFileSync(file, 'utf8')));
  const glyphs = glyphTags(healed);
  const found: Offence[] = [];
  for (const match of healed.matchAll(STRING_LITERAL)) {
    const literal = match[0];
    for (const [, accent] of literal.matchAll(ACCENT_INK)) {
      const tinted = accentAlphaTint(accent).test(literal);
      const onHoverSurface = BG_HOVER_SURFACE.test(literal);
      if (!tinted && !onHoverSurface) continue;
      if (!decoratesWords(healed, match.index, glyphs)) continue;
      found.push({
        file: relative(ROOT, file),
        accent,
        literal: literal.slice(1, -1),
        because: tinted ? 'its own accent tint' : 'the --arc-bg-hover surface',
      });
    }
  }
  return found;
}

/**
 * Known offences, as a ceiling per file. A new one fails the guard, and fixing one
 * needs no change here, because the assertion is `<=`. Only ever lower a number.
 * Any file not named here is held at zero.
 */
const UNFIXED_BUDGET: Readonly<Record<string, number>> = {
  'src/app/components/AmendDialog.tsx': 4,
  'src/app/components/AppearancePreview.tsx': 6,
  'src/app/components/cluster/ClusterOverview.tsx': 1,
  'src/app/components/cluster/ClusterWidgets.tsx': 2,
  'src/app/components/notifications/NotificationPanel.tsx': 2,
  'src/app/components/pr/PRRows.tsx': 2,
  'src/app/components/PRBadge.tsx': 1,
  'src/app/components/repoCardParts.tsx': 5,
  'src/app/components/security/FixPanel.tsx': 1,
  'src/app/components/security/FixWorkflowPanel.tsx': 5,
  'src/app/components/security/ScanPanel.tsx': 1,
  'src/app/components/settings/RepositoriesSettings.tsx': 1,
  'src/app/components/settings/SegmentedControl.tsx': 1,
  'src/app/components/UpdateBanner.tsx': 1,
  'src/app/shell/Dock.tsx': 2,
  'src/app/skins/ledger/CodexCatalog.tsx': 5,
  'src/app/skins/ledger/PullRequestList.tsx': 3,
  'src/app/views/CodexCantripsTab.tsx': 3,
  'src/app/views/RepositoriesView.tsx': 1,
};

const sources = SOURCE_ROOTS.flatMap((root) => collectSources(root));
const offences = sources.flatMap(offencesIn);

const countByFile = offences.reduce<Record<string, number>>((acc, o) => {
  acc[o.file] = (acc[o.file] ?? 0) + 1;
  return acc;
}, {});

describe('no element paints a label in its own background accent', () => {
  it('scans the real component sources', () => {
    expect(sources.length).toBeGreaterThan(100);
  });

  it('finds no offence in the shared control vocabulary', () => {
    expect(
      offences
        .filter((o) => o.file.endsWith('lib/controls.ts'))
        .map((o) => `${o.file} [${o.accent} on ${o.because}] ${o.literal}`),
    ).toEqual([]);
  });

  it.each(Object.keys(countByFile).sort())('%s stays within its budget', (file) => {
    const budget = UNFIXED_BUDGET[file] ?? 0;
    const detail = offences
      .filter((o) => o.file === file)
      .map((o) => `  [${o.accent} on ${o.because}] ${o.literal}`)
      .join('\n');
    expect(
      countByFile[file],
      `${file} has ${countByFile[file]} accent-ink offences, budget ${budget}.\n` +
        `Use accentAction/accentBadge from lib/controls.ts.\n${detail}`,
    ).toBeLessThanOrEqual(budget);
  });

  /**
   * An entry for a file that was removed or renamed implies debt that is not there.
   */
  it('carries no budget entries for files that no longer exist', () => {
    const scanned = new Set(sources.map((f) => relative(ROOT, f)));
    expect(Object.keys(UNFIXED_BUDGET).filter((f) => !scanned.has(f))).toEqual([]);
  });

  /**
   * A guard whose pattern is broken finds nothing, just as on clean code. Prove that
   * the matcher still recognises the defect.
   */
  it('still recognises the original defect', () => {
    const defect =
      "'flex items-center gap-2 px-4 py-2 rounded-md bg-[var(--arc-accent-purple)]/20 " +
      "text-[var(--arc-accent-purple)] hover:bg-[var(--arc-accent-purple)]/30'";
    const [literal] = defect.match(STRING_LITERAL) ?? [];
    expect(literal).toBeDefined();
    const [, accent] = [...(literal ?? '').matchAll(ACCENT_INK)][0] ?? [];
    expect(accent).toBe('purple');
    expect(accentAlphaTint('purple').test(literal ?? '')).toBe(true);
  });

  /** …and that a class string split by a concatenation does not slip past. */
  it('sees through a class string split across a concatenation', () => {
    const split = "const x = 'bg-[var(--arc-accent-cyan)]/20 ' + 'text-[var(--arc-accent-cyan)]';";
    const [literal] = split.replace(CONCAT_SEAM, '').match(STRING_LITERAL) ?? [];
    expect(accentAlphaTint('cyan').test(literal ?? '')).toBe(true);
    expect([...(literal ?? '').matchAll(ACCENT_INK)]).toHaveLength(1);
  });
});
