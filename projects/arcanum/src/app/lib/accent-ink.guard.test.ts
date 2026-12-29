// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { relative } from 'node:path';
import { collectSources, glyphTags, jsxElementAt, rendersWords, stripComments } from '../../testing/jsxScan';

/**
 * Drift guard: no element may paint a *label* in the same accent that tints its
 * own background, and none may paint accent ink onto `--arc-bg-hover`.
 *
 * `controls.contrast.test.ts` proves the shared vocabulary in `lib/controls.ts`
 * is legible. It cannot prove anyone *uses* it. The failure this repository
 * actually suffered was not a bad constant — it was the same class string
 * hand-copied into ~37 components:
 *
 *     bg-[var(--arc-accent-purple)]/20 text-[var(--arc-accent-purple)]
 *     hover:bg-[var(--arc-accent-purple)]/30
 *
 * Every copy failed WCAG AA 4.5:1, and no amount of lifting `--arc-accent-purple`
 * could fix it: the tint is *derived from* the accent, so raising the accent
 * raises the ink and its background together. The only fix is structural — an
 * opaque `color-mix` fill with ink from the text ramp — and the only thing that
 * keeps it fixed is a check that reads the sources.
 *
 * So this walks the real component sources and fails on any single class string
 * that pairs accent ink with an alpha tint of the *same* accent, at rest or on
 * hover. It is deliberately a source scan rather than a type-level constraint:
 * CI runs `vite build`, which strips types with esbuild, and there is no `tsc`
 * step in any workflow, so a compile-time-only guard would never fire.
 */

// Vitest runs with the package root as cwd (see vite.config.ts).
const ROOT = process.cwd();

/**
 * Scanned app-wide so a narrowly scoped assertion cannot miss shared components.
 * Mutation testing caught an earlier narrow scan by reverting a fix in
 * `RepoDetailContent.tsx` while leaving the suite green.
 *
 * See also the two sibling cases in `themes.contrast.test.ts` (the `bgHover`
 * surface exclusion and `EXPECTED_TEXT_ACCENTS`), which failed the same way.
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
 * The second shape, found only after the first was fixed: accent ink declared in
 * the same breath as a `--arc-bg-hover` background.
 *
 * For example, `hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-accent-cyan)]`
 * on a reply button means cyan text on `--arc-bg-hover` by
 * construction, not by accident of nesting. That is a *neutral* background, so the
 * same-accent rule above cannot see it, and it is the one surface accents do not
 * clear: lifting the tokens to the text floor brought every accent over 4.5:1 on bg-deep,
 * bg-alt and bg-surface, but on bg-hover red still fails in all seven themes at
 * 3.46:1 and cyan in three at 4.12:1.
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
 * A lucide glyph is a non-text graphic and owes WCAG 1.4.11's 3:1, not 4.5:1, and the
 * accents already clear 3:1 on every surface. So icon-only sites are not defects — but
 * "which of these is an icon" used to be a hand-written list of exact class strings,
 * which had to be extended every time the scan widened. That is the same trap as the
 * frozen token list in `themes.contrast.test.ts`: a list that must grow whenever
 * coverage improves will eventually be grown instead of the coverage.
 *
 * So it is a *rule* now. `rendersWords` reads the element's actual content and defaults
 * to "words" for anything it cannot positively identify as a graphic, so an unfamiliar
 * shape fails the guard rather than slipping past it. A class string that is not
 * attached to a JSX element at all — a shared `const` assembled elsewhere — is likewise
 * treated as words, because the guard cannot see where it lands.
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
 * Pre-existing debt, outside the scope of the PRs that built `lib/controls.ts`.
 *
 * Widening the scan to the whole app surfaced more sites of the same defect class.
 * Fixing them is real work with real visual consequences and
 * belongs in its own change, but the alternative -- leaving the guard narrowed until
 * someone gets to them -- is exactly the failure this file now documents. So the
 * residual is recorded as a per-file *ceiling* instead.
 *
 * This is a frozen list, which `themes.contrast.test.ts` has good reason to distrust.
 * The difference is the direction it pushes. `EXPECTED_TEXT_ACCENTS` froze a set of
 * *correct* states, so the cheapest way to green it was to leave a defect in place. This
 * freezes *known defects* as an upper bound: a new offence reds the guard, and fixing one
 * is free because the assertion is `<=`. A ratchet can only be obeyed by improving.
 *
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
   * A budget for a file that no longer exists, or that was renamed, is a hole: the
   * offences move to a new path and land under a fresh zero, which is fine — but the
   * stale entry stays behind implying debt that is not there. Cheap to check.
   */
  it('carries no budget entries for files that no longer exist', () => {
    const scanned = new Set(sources.map((f) => relative(ROOT, f)));
    expect(Object.keys(UNFIXED_BUDGET).filter((f) => !scanned.has(f))).toEqual([]);
  });

  /**
   * A guard that finds nothing because its pattern is broken passes exactly like
   * a guard that finds nothing because the code is clean. Prove the matcher still
   * recognises the defect it was written for.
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

  /** …and that a healed concatenation seam cannot be used to smuggle one past. */
  it('sees through a class string split across a concatenation', () => {
    const split = "const x = 'bg-[var(--arc-accent-cyan)]/20 ' + 'text-[var(--arc-accent-cyan)]';";
    const [literal] = split.replace(CONCAT_SEAM, '').match(STRING_LITERAL) ?? [];
    expect(accentAlphaTint('cyan').test(literal ?? '')).toBe(true);
    expect([...(literal ?? '').matchAll(ACCENT_INK)]).toHaveLength(1);
  });
});
