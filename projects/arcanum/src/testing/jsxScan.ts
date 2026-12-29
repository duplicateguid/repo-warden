/**
 * A very small JSX reader, used only by the contrast guards. They ask two things of
 * component source that a flat regex cannot answer: is this accent inside the
 * element that paints the hover background, and does this element render words or
 * just an icon?
 *
 * It is not a parser. It handles the shapes this codebase writes, and takes anything
 * it cannot identify as a graphic for text, so that an unfamiliar shape fails a
 * guard rather than slipping past.
 */

import { readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

/** Recursively collect non-test .ts/.tsx sources under a root. */
export function collectSources(dir: string, out: string[] = []): string[] {
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) {
      collectSources(full, out);
    } else if (/\.(ts|tsx)$/.test(entry) && !/\.(test|spec)\.tsx?$/.test(entry)) {
      out.push(full);
    }
  }
  return out;
}

/**
 * Strip block and line comments before scanning. A token *named* in a doc comment is
 * not a usage, and commented-out code is not a live call site.
 */
export function stripComments(src: string): string {
  // Blanked rather than deleted: callers index back into the result to locate the JSX
  // element around a match, so every offset must still line up with the original source.
  const blank = (m: string) => m.replaceAll(/[^\n]/g, ' ');
  return src.replaceAll(/\/\*[\s\S]*?\*\//g, blank).replaceAll(/\/\/[^\n]*/g, blank);
}

/** Index just past the `>` that closes the opening tag starting at `from`. */
function openingTagEnd(src: string, from: number): number {
  let brace = 0;
  let quote: string | null = null;
  for (let i = from; i < src.length; i++) {
    const c = src[i];
    if (quote) {
      if (c === quote) {
        quote = null;
      }
      continue;
    }
    if (c === '"' || c === "'" || c === '`') { quote = c; continue; }
    if (c === '{') brace++;
    else if (c === '}') brace--;
    else if (c === '>' && brace === 0) return i;
  }
  return src.length;
}

/**
 * The element whose *opening tag* still encloses `at`.
 *
 * Not merely the nearest `<` going backwards: a prop can hold a complete element —
 * `icon={<RotateCcw />}` — and that child has already closed by the time we reach a
 * later attribute, so taking it would attribute the class string to the icon rather
 * than to the component carrying it.
 */
function enclosingOpenTag(src: string, at: number): { tag: string; start: number } | null {
  let start = at;
  for (;;) {
    while (start > 0 && src[start] !== '<') start--;
    const name = /^<([A-Za-z][\w.]*)/.exec(src.slice(start));
    if (!name) return null;
    if (openingTagEnd(src, start) > at) return { tag: name[1], start };
    if (start === 0) return null;
    start--;
  }
}

/** Index of the `</tag>` closing the element opened at `from`, honouring nesting, or -1. */
function matchingCloseIndex(src: string, tag: string, from: number): number {
  const close = `</${tag}>`;
  const openRe = new RegExp(String.raw`<${tag}[\s/>]`, 'g');
  let cursor = from;
  let depth = 1;
  while (depth > 0) {
    const nextClose = src.indexOf(close, cursor);
    if (nextClose === -1) return -1;
    openRe.lastIndex = cursor;
    const nextOpen = openRe.exec(src);
    if (nextOpen && nextOpen.index < nextClose) {
      depth++;
      cursor = nextOpen.index + 1;
      continue;
    }
    depth--;
    cursor = nextClose + close.length;
    if (depth === 0) return nextClose;
  }
  return -1;
}

/**
 * The JSX element whose opening tag contains `at`, with its content.
 *
 * Three separable jobs, kept separate: find the enclosing open tag, find where that tag
 * ends, and — if it is not self-closing — find its matching close. This is a hand-rolled
 * reader that three contrast guards depend on, so if it is subtly wrong all three are
 * wrong and green; it is worth being readable.
 */
export function jsxElementAt(src: string, at: number): { tag: string; inner: string; end: number } | null {
  const open = enclosingOpenTag(src, at);
  if (!open) return null;
  const tagEnd = openingTagEnd(src, open.start);
  if (src[tagEnd - 1] === '/') return { tag: open.tag, inner: '', end: tagEnd + 1 };
  const contentEnd = matchingCloseIndex(src, open.tag, tagEnd + 1);
  if (contentEnd === -1) return null;
  return {
    tag: open.tag,
    inner: src.slice(tagEnd + 1, contentEnd),
    end: contentEnd + open.tag.length + 3,
  };
}

/**
 * Does this element render *words*, as opposed to a glyph? WCAG asks 3:1 of an icon
 * (1.4.11) and 4.5:1 of a label (1.4.3).
 *
 * Anything that cannot be identified as a glyph counts as words, so an unrecognised
 * shape fails the guard rather than slipping past it.
 */
/**
 * Tags imported from `lucide-react`, i.e. the ones that really are bare glyphs.
 *
 * Derived from the file's own imports rather than named in a list, so a new icon is
 * recognised the day it is used and a component that merely *looks* like an icon is not.
 * Everything else is assumed to render words: `<QuickActionButton label="Sync" />` is
 * self-closing and has no JSX children, but it certainly paints a word.
 */
export function glyphTags(src: string): Set<string> {
  const tags = new Set<string>();
  for (const [, names] of src.matchAll(/import\s*\{([^}]*)\}\s*from\s*['"]lucide-react['"]/g)) {
    for (const raw of names.split(',')) {
      const name = raw.trim().split(' as ').pop()?.trim();
      if (name) tags.add(name);
    }
  }
  return tags;
}

/**
 * Replace every self-closing element with `glyph`. `openingTagEnd` skips strings and
 * braces, so a `>` in an attribute does not end the element.
 *
 * A marker is left rather than nothing, so the expression analysis below still sees
 * that *something* renders there.
 */
function collapseSelfClosing(src: string, glyph: string): string {
  let out = '';
  let i = 0;
  while (i < src.length) {
    if (src[i] === '<' && /[A-Za-z]/.test(src[i + 1] ?? '')) {
      const end = openingTagEnd(src, i);
      if (end < src.length && src[end - 1] === '/') {
        out += glyph;
        i = end + 1;
        continue;
      }
    }
    out += src[i];
    i++;
  }
  return out;
}

/**
 * Replace each top-level `{…}` group with `fn(body)`. Braces are matched by depth: a
 * pattern would miss a deeper expression, which could then be read as words.
 */
function replaceBraceGroups(src: string, fn: (body: string) => string): string {
  let out = '';
  let i = 0;
  while (i < src.length) {
    if (src[i] !== '{') {
      out += src[i];
      i++;
      continue;
    }
    let depth = 0;
    let j = i;
    for (; j < src.length; j++) {
      if (src[j] === '{') depth++;
      else if (src[j] === '}') {
        depth--;
        if (depth === 0) break;
      }
    }
    if (j >= src.length) {
      out += src.slice(i);
      break;
    }
    out += fn(src.slice(i + 1, j));
    i = j + 1;
  }
  return out;
}

export function rendersWords(inner: string): boolean {
  const GLYPH = '\u0000';
  let text = collapseSelfClosing(inner, GLYPH);

  // What a `{…}` container renders is not the whole expression: in `{busy ? <A/> : <B/>}`
  // the identifier `busy` is a *condition*, and in `{ok && <A/>}` so is `ok`. Attribute
  // values are likewise never rendered — which is why "does this expression contain a
  // letter" is the wrong question and `className="w-4 h-4"` would answer it wrongly.
  text = replaceBraceGroups(text, (body) => (expressionRendersWords(body, GLYPH) ? 'X' : ''));

  // Remaining markup belongs to nested elements with content; keep their text nodes.
  text = stripTags(text).split(GLYPH).join('');
  return /[A-Za-z0-9]/.test(text);
}

/**
 * Drop `<…>` spans, keeping the text between them.
 *
 * It is a scan because CodeQL and Sonar report `replace(/<[^>]*>/g, '')`, although
 * nothing here is a sanitizer: the result never reaches a DOM. It returns what that
 * regex does (jsxScan.stripTags.test.ts). An unterminated `<` is kept as text, so
 * that an element which cannot be parsed counts as words.
 */
export function stripTags(src: string): string {
  let out = '';
  let i = 0;
  while (i < src.length) {
    if (src[i] !== '<') {
      out += src[i];
      i++;
      continue;
    }
    const close = src.indexOf('>', i + 1);
    if (close === -1) {
      out += src.slice(i);
      break;
    }
    i = close + 1;
  }
  return out;
}

/** Index of `needle` at nesting depth 0, ignoring strings, or -1. */
function topLevelIndex(src: string, needle: string): number {
  let depth = 0, quote: string | null = null;
  for (let i = 0; i < src.length; i++) {
    const c = src[i];
    if (quote) {
      if (c === quote && src[i - 1] !== '\\') {
        quote = null;
      }
      continue;
    }
    if (c === '"' || c === "'" || c === '`') { quote = c; continue; }
    if ('([{'.includes(c)) depth++;
    else if (')]}'.includes(c)) depth--;
    else if (depth === 0 && src.startsWith(needle, i) && !(needle === '?' && src[i + 1] === '.')) return i;
  }
  return -1;
}

/** Does a JSX expression container render words, once its conditions are discounted? */
function expressionRendersWords(expr: string, glyph: string): boolean {
  const question = topLevelIndex(expr, '?');
  let branches: string[];
  if (question === -1) {
    const and = topLevelIndex(expr, '&&');
    branches = and === -1 ? [expr] : [expr.slice(and + 2)];
  } else {
    const rest = expr.slice(question + 1);
    const colon = topLevelIndex(rest, ':');
    branches = colon === -1 ? [rest] : [rest.slice(0, colon), rest.slice(colon + 1)];
  }
  // A branch renders no words when it is a graphic, empty, or a literal with no
  // alphanumerics (`'\u25be'`, `'\u2014'` — decoration that carries no reading).
  return !branches.every((branch) => {
    const b = branch.trim();
    return b === '' || b === glyph || /^(["'`])[^A-Za-z0-9]*\1$/.test(b);
  });
}

