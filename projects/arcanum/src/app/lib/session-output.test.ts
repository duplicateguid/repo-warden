// @vitest-environment node
import { describe, expect, it } from 'vitest';
import type { SessionEntry } from '../api/client';
import {
  MONO_FONT,
  escapeHtml,
  formatExitLine,
  formatSessionDate,
  formatTime,
  findBlockIndex,
  groupOutputBlocks,
  lineColor,
  linkifyHtml,
  scrollPositions,
  sessionEntriesToOutput,
} from './session-output';

describe('session output formatting helpers', () => {
  it('exports the monospace font stack and a reusable scroll position cache', () => {
    expect(MONO_FONT).toContain('JetBrains Mono');
    expect(scrollPositions).toBeInstanceOf(Map);

    scrollPositions.set('repo-a', 42);
    expect(scrollPositions.get('repo-a')).toBe(42);
    scrollPositions.delete('repo-a');
  });

  it('escapes special HTML characters without changing plain text', () => {
    expect(escapeHtml('plain text')).toBe('plain text');
    expect(escapeHtml('<span>one & two</span>')).toBe('&lt;span&gt;one &amp; two&lt;/span&gt;');
  });

  it('formats times using the same locale options as the UI', () => {
    const timestamp = '2026-06-30T17:04:05.000Z';

    expect(formatTime(timestamp)).toBe(new Date(timestamp).toLocaleTimeString('en-US', { hour12: false }));
  });

  it('formats session dates for today, yesterday, and older entries', () => {
    const today = new Date();
    const yesterday = new Date(today);
    yesterday.setDate(yesterday.getDate() - 1);
    const older = new Date('2020-01-02T12:00:00.000Z');

    expect(formatSessionDate(today.toISOString())).toBe('Today');
    expect(formatSessionDate(yesterday.toISOString())).toBe('Yesterday');
    expect(formatSessionDate(older.toISOString())).toBe(
      older.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' }),
    );
  });

  it.each([
    [0, '2s', { text: '✓ Done (2s)', stream: 'success' }],
    [127, '10ms', { text: '✗ Exit 127 (10ms)', stream: 'error' }],
  ])('formats exit code %i', (exitCode, duration, expected) => {
    expect(formatExitLine(exitCode, duration)).toEqual(expected);
  });

  it('wraps http and https URLs in safe anchors without linkifying trailing punctuation', () => {
    const result = linkifyHtml('Read https://example.test/docs?q=1 and (http://localhost:5173/path).');

    expect(result).toContain('href="https://example.test/docs?q=1"');
    expect(result).toContain('target="_blank"');
    expect(result).toContain('rel="noopener noreferrer"');
    expect(result).toContain('href="http://localhost:5173/path"');
    expect(result).toContain('</a>).');
  });
});

describe('findBlockIndex', () => {
  const line = (stream: string) => ({ text: stream, stream });
  // 0 separator, 1-3 a command, 4 separator, 5 a command, 6-7 a command
  const blocks = groupOutputBlocks([
    line('separator'), line('command'), line('stdout'), line('success'),
    line('separator'), line('command'), line('command'), line('stdout'),
  ]);

  it.each([
    [0, -1], [1, 0], [2, 0], [3, 0], [4, -1], [5, 1], [6, 2], [7, 2], [8, -1],
  ])('finds the block of line %i', (index, block) => {
    expect(findBlockIndex(blocks, index)).toBe(block);
  });

  it('finds nothing without blocks', () => {
    expect(findBlockIndex([], 0)).toBe(-1);
  });
});

describe('groupOutputBlocks', () => {
  const output = [
    { text: 'orphan', stream: 'stdout' },
    { text: '$ first', stream: 'command' },
    { text: 'out', stream: 'stdout' },
    { text: 'err', stream: 'stderr' },
    { text: '── Today ──', stream: 'separator' },
    { text: '▸ trimmed', stream: 'trimmed' },
    { text: '✓ Done', stream: 'success' },
    { text: '$ second', stream: 'command' },
    { text: 'done', stream: 'stdout' },
  ];

  it('groups command and trimmed blocks, closing them at separators or the next command', () => {
    expect(groupOutputBlocks(output)).toEqual([
      { commandIndex: 1, startIndex: 1, endIndex: 3, commandText: '$ first' },
      { commandIndex: 5, startIndex: 5, endIndex: 6, commandText: '▸ trimmed' },
      { commandIndex: 7, startIndex: 7, endIndex: 8, commandText: '$ second' },
    ]);
  });
});

describe('sessionEntriesToOutput', () => {
  function entry(overrides: Partial<SessionEntry> = {}): SessionEntry {
    return {
      id: 'entry-1',
      timestamp: '2020-01-02T15:04:05.000Z',
      tab: 'terminal',
      command: 'pnpm test',
      output: [
        { text: 'stdout line', stream: 'stdout' },
        { text: 'stderr line', stream: 'stderr' },
      ],
      exit_code: 0,
      duration: '1s',
      source: 'manual',
      ...overrides,
    };
  }

  it('converts normal entries with date separators, source badges, output streams, and exit lines', () => {
    const first = entry({ id: 'first', source: 'cantrip:daily' });
    const second = entry({ id: 'second', command: 'echo ok', output: [{ text: 'ok', stream: 'stdout' }] });

    expect(sessionEntriesToOutput([first, second], new Set())).toEqual([
      { text: '── Jan 2, 2020 ──', stream: 'separator' },
      { text: '$ pnpm test  [cantrip:daily]', stream: 'command', timestamp: formatTime(first.timestamp) },
      { text: 'stdout line', stream: 'stdout' },
      { text: 'stderr line', stream: 'stderr' },
      { text: '✓ Done (1s)', stream: 'success' },
      { text: '$ echo ok', stream: 'command', timestamp: formatTime(second.timestamp) },
      { text: 'ok', stream: 'stdout' },
      { text: '✓ Done (1s)', stream: 'success' },
    ]);
  });

  it('adds a new date separator when entries cross day boundaries', () => {
    const lines = sessionEntriesToOutput([
      entry({ id: 'first', timestamp: '2020-01-02T15:04:05.000Z' }),
      entry({ id: 'second', timestamp: '2020-01-03T15:04:05.000Z' }),
    ], new Set());

    expect(lines.filter(line => line.stream === 'separator').map(line => line.text)).toEqual([
      '── Jan 2, 2020 ──',
      '── Jan 3, 2020 ──',
    ]);
  });

  it('collapses long output until the entry id is expanded', () => {
    const longOutput = Array.from({ length: 25 }, (_, index) => ({ text: `line ${index}`, stream: index % 2 === 0 ? 'stdout' : 'stderr' }));
    const collapsed = sessionEntriesToOutput([entry({ id: 'long', output: longOutput })], new Set());
    const expanded = sessionEntriesToOutput([entry({ id: 'long', output: longOutput })], new Set(['long']));

    expect(collapsed.map(line => line.text)).toEqual([
      '── Jan 2, 2020 ──',
      '$ pnpm test',
      'line 0',
      'line 1',
      'line 2',
      '▸ 19 more lines — click to expand [long]',
      'line 22',
      'line 23',
      'line 24',
      '✓ Done (1s)',
    ]);
    expect(collapsed.find(line => line.stream === 'collapsed')).toEqual({
      text: '▸ 19 more lines — click to expand [long]',
      stream: 'collapsed',
    });
    expect(expanded).toHaveLength(28);
    expect(expanded.slice(2, 27).map(line => line.text)).toEqual(longOutput.map(line => line.text));
  });

  it('renders trimmed entries as a single summary line with an exit icon and badge', () => {
    expect(sessionEntriesToOutput([
      entry({ trimmed: true, exit_code: 2, duration: '3m', source: 'golem:run' }),
    ], new Set())).toEqual([
      { text: '── Jan 2, 2020 ──', stream: 'separator' },
      { text: '▸ pnpm test — ✗ exit 2, 3m  [golem:run]', stream: 'trimmed', timestamp: formatTime('2020-01-02T15:04:05.000Z') },
    ]);
  });
});

describe('lineColor', () => {
  it.each([
    ['command', 'text-[var(--arc-accent-cyan)]'],
    ['stdout', 'text-[var(--arc-text-secondary)]'],
    ['stderr', 'text-[var(--arc-accent-red)] border-l-2 border-[var(--arc-accent-red)]/40 pl-2'],
    ['error', 'text-[var(--arc-accent-red)]'],
    ['success', 'text-[var(--arc-accent-green)]'],
    ['separator', 'text-[var(--arc-text-muted)]'],
    ['trimmed', 'text-[var(--arc-text-muted)] italic'],
    ['collapsed', 'text-[var(--arc-accent-blue)] cursor-pointer hover:text-[var(--arc-text-primary)]'],
    ['unknown', 'text-[var(--arc-text-secondary)]'],
  ])('returns the CSS class for %s streams', (stream, expected) => {
    expect(lineColor(stream)).toBe(expected);
  });
});
