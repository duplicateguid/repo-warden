// @vitest-environment node
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import type { Cantrip } from '../api/client';
import {
  DEFAULT_GROUP,
  FALLBACK_REASON,
  FLEET_GROUP,
  ecosystemReason,
  expandForTerminal,
  placeholderProblem,
  filterEntries,
  filterTargets,
  fleetEntries,
  groupEntries,
  needsProbe,
  partitionCantrips,
  repoIdFromPath,
  shellQuote,
  fleetRunCommand,
} from './cantripPalette';

function cantrip(overrides: Partial<Cantrip> = {}): Cantrip {
  return { description: 'Do it', run: 'true', scope: 'single', trigger: 'manual', ...overrides };
}

const names = (entries: { name: string }[]) => entries.map((e) => e.name);

describe('partitionCantrips', () => {
  const cantrips = {
    plain: cantrip({ description: 'Plain' }),
    fleet: cantrip({ scope: 'all' }),
    auto: cantrip({ trigger: 'auto' }),
    go: cantrip({ ecosystem: 'go' }),
    ruby: cantrip({ ecosystem: 'ruby' }),
    remote: cantrip({ condition: 'git remote', reason: 'No remote configured' }),
    guarded: cantrip({ condition: 'test -f x' }),
    unnamed: cantrip({ description: '' }),
  };

  it.each<{ label: string; availability: Record<string, boolean>; runnable: string[]; hidden: string[] }>([
    { label: 'nothing probed yet', availability: {}, runnable: ['plain', 'go', 'remote', 'guarded', 'unnamed'], hidden: ['ruby'] },
    { label: 'condition failed', availability: { remote: false, guarded: false }, runnable: ['plain', 'go', 'unnamed'], hidden: ['ruby', 'remote', 'guarded'] },
    { label: 'condition passed', availability: { remote: true }, runnable: ['plain', 'go', 'remote', 'guarded', 'unnamed'], hidden: ['ruby'] },
  ])('splits runnable from hidden when $label', ({ availability, runnable, hidden }) => {
    const result = partitionCantrips(cantrips, ['go'], availability);
    expect(names(result.runnable)).toEqual(runnable);
    expect(names(result.hidden)).toEqual(hidden);
  });

  it('gives each hidden cantrip a reason', () => {
    const { hidden } = partitionCantrips(cantrips, undefined, { remote: false, guarded: false });
    const reasons = Object.fromEntries(hidden.map((h) => [h.name, h.reason]));
    expect(reasons).toEqual({
      go: ecosystemReason('go'),
      ruby: ecosystemReason('ruby'),
      remote: 'No remote configured',
      guarded: FALLBACK_REASON,
    });
  });

  it('falls back to the name and the default group', () => {
    const { runnable } = partitionCantrips({ unnamed: cantrip({ description: '' }) }, [], {});
    expect(runnable[0]).toMatchObject({ label: 'unnamed', group: DEFAULT_GROUP });
  });
});

describe('needsProbe', () => {
  it.each([
    { label: 'no conditions', cantrips: { a: cantrip() }, expected: false },
    { label: 'a condition on a listed cantrip', cantrips: { a: cantrip({ condition: 'true' }) }, expected: true },
    { label: 'a condition on another ecosystem', cantrips: { a: cantrip({ condition: 'true', ecosystem: 'ruby' }) }, expected: false },
    { label: 'a condition on a fleet cantrip', cantrips: { a: cantrip({ condition: 'true', scope: 'all' }) }, expected: false },
  ])('is $expected with $label', ({ cantrips, expected }) => {
    expect(needsProbe(cantrips, ['go'])).toBe(expected);
  });
});

describe('filterEntries and groupEntries', () => {
  const { runnable } = partitionCantrips(
    {
      pull: cantrip({ description: 'Pull with rebase', group: 'Git' }),
      push: cantrip({ description: 'Push branch', group: 'Git' }),
      gc: cantrip({ description: 'Collect garbage', group: 'Cleanup' }),
    },
    [],
    {},
  );

  it.each([
    { query: '', expected: ['pull', 'push', 'gc'] },
    { query: '  PU ', expected: ['pull', 'push'] },
    { query: 'cleanup', expected: ['gc'] },
    { query: 'gc', expected: ['gc'] },
    { query: 'zzz', expected: [] },
  ])('filters by "$query"', ({ query, expected }) => {
    expect(names(filterEntries(runnable, query))).toEqual(expected);
  });

  it('groups in first-seen order', () => {
    expect(groupEntries(runnable).map(([group, items]) => [group, names(items)])).toEqual([
      ['Git', ['pull', 'push']],
      ['Cleanup', ['gc']],
    ]);
  });
});

describe('shellQuote', () => {
  it.each([
    { label: 'a plain path', value: '/work/my-repo_1.0', expected: '/work/my-repo_1.0' },
    { label: 'an empty value', value: '', expected: `''` },
    { label: 'a space', value: 'my repo', expected: `'my repo'` },
    { label: 'command substitution', value: '$(touch x)', expected: `'$(touch x)'` },
    { label: 'backticks', value: '`touch x`', expected: "'`touch x`'" },
    { label: 'a single quote', value: `it's`, expected: String.raw`'it'\''s'` },
    { label: 'a double quote', value: 'a"b', expected: `'a"b'` },
    { label: 'a semicolon', value: 'a;b', expected: `'a;b'` },
    { label: 'a newline', value: 'a\nb', expected: `'a\nb'` },
    { label: 'a trailing newline', value: 'a\n', expected: `'a\n'` },
    { label: 'a backslash', value: String.raw`a\b`, expected: String.raw`'a'\\'b'` },
    { label: 'a backslash then a quote', value: String.raw`\'$(touch x)`, expected: String.raw`''\\''\''$(touch x)'` },
    { label: 'non-ASCII text', value: 'café', expected: `'café'` },
  ])('quotes $label', ({ value, expected }) => {
    expect(shellQuote(value)).toBe(expected);
  });
});

describe('expandForTerminal', () => {
  it.each([
    { run: 'cd {repo} && echo {repo.name}', path: '/work/acme', expected: 'cd /work/acme && echo acme' },
    { run: 'echo {repo.name}', path: 'acme', expected: 'echo acme' },
    { run: 'echo {repo.branch}', path: '/work/acme', expected: 'echo "$(git -C /work/acme branch --show-current)"' },
    { run: 'echo {repo.branch}', path: '/w/a b', expected: `echo "$(git -C '/w/a b' branch --show-current)"` },
    { run: 'echo "== "{repo.name}" =="', path: '/w/$(touch x)', expected: `echo "== "'$(touch x)'" =="` },
    { run: 'cat {repo}/README.md', path: '/w/a;b', expected: `cat '/w/a;b'/README.md` },
    { run: 'cd {repo}', path: '/w/{repo.name} x', expected: `cd '/w/{repo.name} x'` },
    { run: 'cd {repo}', path: "/w/$&$'", expected: String.raw`cd '/w/$&$'\'''` },
    { run: 'echo {unknown}', path: '/w/a', expected: 'echo {unknown}' },
  ])('expands $run for $path', ({ run, path, expected }) => {
    expect(expandForTerminal(run, path)).toBe(expected);
  });
});

const read = (file: string) => readFileSync(resolve(process.cwd(), file), 'utf8');

/** The `run` scripts of a cantrip file, whether inline, quoted or in a block. */
function runScripts(yaml: string): string[] {
  return [...yaml.matchAll(/^ {2}run: (\|\n(?: {4}.*\n|\n)+|.*)$/gm)].map(([, value]) => {
    if (value.startsWith('|')) return value.slice(2).replace(/^ {4}/gm, '');
    return value.startsWith(`'`) ? value.slice(1, -1).replaceAll(`''`, `'`) : value;
  });
}

describe('placeholderProblem', () => {
  const cases = JSON.parse(read('internal/cantrip/testdata/placeholder_cases.json')) as Array<{
    name: string;
    template: string;
    reason: string;
  }>;

  it.each(cases)('judges $name', ({ template, reason }) => {
    if (reason) expect(placeholderProblem(template)).toContain(reason);
    else expect(placeholderProblem(template)).toBeNull();
  });

  it('says how to fix a quoted placeholder', () => {
    expect(placeholderProblem(`echo '{repo.name}'`)).toBe(
      '{repo.name} is inside quotes; write it outside them, for example echo "== "{repo.name}" =="',
    );
  });

  it('accepts every bundled fleet cantrip', () => {
    const bundled = read('internal/codex/registry/cantrips/fleet.yaml');
    expect(bundled).toBe(read('../../plugins/cantrips/fleet.yaml'));
    const scripts = runScripts(bundled);
    expect(scripts).toHaveLength(bundled.match(/^ {2}run:/gm)?.length ?? 0);
    expect(scripts.filter((s) => s.includes('{repo.name}'))).not.toHaveLength(0);
    expect(scripts.map(placeholderProblem)).toEqual(scripts.map(() => null));
  });
});

describe('expandForTerminal refusals', () => {
  const CONTROL = 'control character';
  const TOO_LONG = '4096 bytes';
  const hostile = `/work/${'a'.repeat(8)}${'\u0001'.repeat(205)}\ntouch pwned\n`;

  it.each([
    { label: 'the line-overflow reproduction', run: 'echo {repo.name}', path: hostile, error: CONTROL },
    { label: 'Ctrl-C', run: 'cd {repo}', path: '/w/a\u0003b', error: CONTROL },
    { label: 'DEL', run: 'cd {repo}', path: '/w/a\u007fb', error: CONTROL },
    { label: 'a newline', run: 'echo {repo.branch}', path: '/w/a\nb', error: CONTROL },
    { label: 'NEL', run: 'echo {repo.name}', path: '/w/a\u0085b', error: CONTROL },
    { label: 'a line separator', run: 'cd {repo}', path: '/w/a\u2028b', error: CONTROL },
    { label: 'a paragraph separator', run: 'cd {repo}', path: '/w/a\u2029b', error: CONTROL },
    { label: 'a long line', run: 'cd {repo}', path: `/${'a'.repeat(4092)}`, error: TOO_LONG },
    { label: 'a long line of multibyte text', run: `ok\n${'é'.repeat(2048)}`, path: '/w', error: TOO_LONG },
    { label: 'a quoted placeholder', run: `echo '{repo.name}'`, path: '/w/a;touch pwned;b', error: 'inside quotes' },
  ])('refuses $label', ({ run, path, error }) => {
    expect(() => expandForTerminal(run, path)).toThrow(error);
  });

  it('accepts lines that each fit', () => {
    const run = `${'a'.repeat(4095)}\n${'b'.repeat(4095)}`;
    expect(expandForTerminal(run, '/w')).toBe(run);
  });

  it('ignores the path of a command that does not use it', () => {
    expect(expandForTerminal('echo hi', '/w/a\nb')).toBe('echo hi');
  });
});

describe('fleetEntries', () => {
  it('lists manual fleet cantrips under their group, defaulting to Fleet', () => {
    const fleet = { description: 'Dirty repos', run: 'x', scope: 'all' } as Cantrip;
    const entries = fleetEntries({
      dirty: fleet,
      grouped: { ...fleet, description: '', group: 'Audit' },
      scheduled: { ...fleet, trigger: 'schedule' },
      perRepo: { ...fleet, scope: 'repo' },
    });
    expect(entries.map((e) => [e.name, e.label, e.group])).toEqual([
      ['dirty', 'Dirty repos', FLEET_GROUP],
      ['grouped', 'grouped', 'Audit'],
    ]);
  });
});

describe('filterTargets', () => {
  const targets = [{ id: '1', name: 'Golem' }, { id: '2', name: 'arcanum' }];
  it.each([
    { query: '', expected: ['1', '2'] },
    { query: ' gol ', expected: ['1'] },
    { query: 'zzz', expected: [] },
  ])('matches "$query" by name', ({ query, expected }) => {
    expect(filterTargets(targets, query).map((t) => t.id)).toEqual(expected);
  });
});

describe('repoIdFromPath', () => {
  it.each([
    { path: '/repo/abc', expected: 'abc' },
    { path: '/repo/a%20b/files', expected: 'a b' },
    { path: '/repo', expected: null },
    { path: '/stats', expected: null },
    { path: '/', expected: null },
  ])('reads $expected from $path', ({ path, expected }) => {
    expect(repoIdFromPath(path)).toBe(expected);
  });
});

describe('fleetRunCommand', () => {
  it.each([
    { confirmed: true, want: 'arc cantrip run prune --yes' },
    { confirmed: false, want: 'arc cantrip run prune' },
    { confirmed: undefined, want: 'arc cantrip run prune' },
  ])('builds $want', ({ confirmed, want }) => {
    expect(fleetRunCommand('prune', confirmed)).toBe(want);
  });
});
