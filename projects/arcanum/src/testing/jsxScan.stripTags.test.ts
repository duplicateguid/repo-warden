// @vitest-environment node
import { createHash } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { rendersWords, stripTags } from './jsxScan';

/**
 * `stripTags` replaced `src.replaceAll(/<[^>]*>/g, '')`, which CodeQL reports as
 * incomplete multi-character sanitization (high) and SonarQube as a ReDoS
 * hotspot. Neither is exploitable — this is test-support code reading the
 * repository's own sources, and the result is only ever asked whether it
 * contains a letter — but three contrast guards depend on the function, so the
 * replacement has to be provably the same function, not a plausible rewrite.
 *
 * The obvious way to prove that is to keep the old regex here as a live oracle.
 * That reintroduces the exact flagged pattern in a second file, and rewriting it
 * as `new RegExp('<[^>]*>')` to slip past the scanner would be evasion, not a
 * fix. So the oracle was run once, offline, and its answers are frozen below:
 * the expectations still come from the regex, but the regex itself is gone.
 *
 * Freezing is also the stronger test. A live oracle re-derives the expected
 * answer on every run, so a change in the environment moves the target along
 * with the subject. These values cannot move.
 */

/** `[input, what the replaced regex produced]`, generated once from the oracle. */
const FROZEN: ReadonlyArray<readonly [string, string]> = [
  ['', ''],
  ['hello', 'hello'],
  ['<b>hi</b>', 'hi'],
  ['<span />', ''],
  ['a<b>c</b>d', 'acd'],
  ['<a><b>text</b></a>', 'text'],
  ['<div class="a > b">x</div>', ' b">x'],
  ['a > b', 'a > b'],
  ['<', '<'],
  ['<script', '<script'],
  ['<<script>>', '>'],
  ['<scr<ipt>t>alert(1)</script>', 't>alert(1)'],
  ['<>', ''],
  ['text<', 'text<'],
  ['<a>text', 'text'],
  ['{cond && <Icon />}', '{cond && }'],
  ['<Icon aria-label="Close" />Save', 'Save'],
];

/** The deterministic corpus, reproduced bit-for-bit from a fixed seed. */
function corpus(): string[] {
  const alphabet = [...'<><>abc "/=', '\u0000'];
  let seed = 0x2545f491;
  const rand = () => {
    seed ^= seed << 13;
    seed ^= seed >>> 17;
    seed ^= seed << 5;
    return Math.abs(seed) / 2 ** 31;
  };
  const out: string[] = [];
  for (let n = 0; n < 3000; n++) {
    const len = Math.floor(rand() * 24);
    let s = '';
    for (let i = 0; i < len; i++) s += alphabet[Math.floor(rand() * alphabet.length)];
    out.push(s);
  }
  return out;
}

/** sha256 over `input \x01 regexOutput \x02` for all 3000 corpus strings. */
const CORPUS_DIGEST = '985e5934db075ad5c0384275223bd2a3834bd1eb9c314286542d5ce493d216a6';
const CORPUS_NON_EMPTY = 2850;

describe('stripTags reproduces the regex it replaced', () => {
  it.each(FROZEN)('turns %j into %j', (input, expected) => {
    expect(stripTags(input)).toBe(expected);
  });

  it('reproduces the oracle across 3000 randomised bracket-soup strings', () => {
    const inputs = corpus();
    const hash = createHash('sha256');
    let nonEmpty = 0;
    for (const s of inputs) {
      const out = stripTags(s);
      if (out.length) nonEmpty++;
      hash.update(`${s}\u0001${out}\u0002`);
    }
    // Two guards against a vacuous pass: a generator that silently produced
    // nothing, and one that produced only input stripping to nothing at all.
    expect(inputs).toHaveLength(3000);
    expect(nonEmpty).toBe(CORPUS_NON_EMPTY);
    expect(hash.digest('hex')).toBe(CORPUS_DIGEST);
  });

  it('keeps an unterminated tag as text, so an unparseable element fails closed', () => {
    // The direction matters. Dropping it would make rendersWords answer "no
    // words here", which is precisely how a real contrast defect slips past
    // the guards that consume this.
    expect(stripTags('<span')).toBe('<span');
    expect(rendersWords('<span')).toBe(true);
  });

  it('still strips a well-formed icon element down to nothing', () => {
    expect(stripTags('<Check className="w-4 h-4" />')).toBe('');
    expect(rendersWords('<Check className="w-4 h-4" />')).toBe(false);
  });
});
