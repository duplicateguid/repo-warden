// @vitest-environment node
import { describe, expect, it } from 'vitest';

import type { SessionEntry } from '../api/client';
import {
  collapsedOutputLines,
  commandEntryLine,
  copyOutputTextAndStream,
  dateSeparatorLine,
  escapeHtml,
  sessionEntryToOutputLines,
  shouldCollapseOutput,
  sourceBadge,
  trimmedEntryLine,
  visibleEntryOutputLines,
} from './session-output';

describe('session-output helpers', () => {
  it('escapes all ampersands, less-than and greater-than characters', () => {
    expect(escapeHtml('a & b & c')).toBe('a &amp; b &amp; c');
    expect(escapeHtml('<div><span>')).toBe('&lt;div&gt;&lt;span&gt;');
  });

  function entry(overrides: Partial<SessionEntry> = {}): SessionEntry {
    return {
      id: 'entry-1',
      tab: 'terminal',
      command: 'task dev',
      output: [
        { text: 'line 1', stream: 'stdout' },
        { text: 'line 2', stream: 'stderr' },
      ],
      exit_code: 0,
      duration: '1s',
      timestamp: '2026-06-27T12:34:56.000Z',
      source: 'manual',
      trimmed: false,
      ...overrides,
    };
  }

  describe('session output helper utilities', () => {
    it.each([
      ['missing source', undefined, ''],
      ['manual source', 'manual', ''],
      ['custom source', 'scheduler', '  [scheduler]'],
    ] as const)('formats a %s badge', (_name, source, expected) => {
      expect(sourceBadge(source)).toBe(expected);
    });

    it('builds separator, command, and trimmed entry header lines', () => {
      expect(dateSeparatorLine('Today')).toEqual({ text: '── Today ──', stream: 'separator' });
      expect(commandEntryLine(entry({ source: 'scheduler' }))).toMatchObject({
        text: '$ task dev  [scheduler]',
        stream: 'command',
      });
      expect(trimmedEntryLine(entry({ exit_code: 2, duration: '9s', source: 'automation', trimmed: true }))).toMatchObject({
        text: '▸ task dev — ✗ exit 2, 9s  [automation]',
        stream: 'trimmed',
      });
    });

    it.each([
      ['short output', Array.from({ length: 20 }, (_, index) => ({ text: `${index}`, stream: 'stdout' })), false, false],
      ['long expanded output', Array.from({ length: 21 }, (_, index) => ({ text: `${index}`, stream: 'stdout' })), true, false],
      ['long collapsed output', Array.from({ length: 21 }, (_, index) => ({ text: `${index}`, stream: 'stdout' })), false, true],
    ] as const)('detects whether %s should collapse', (_name, output, isExpanded, expected) => {
      expect(shouldCollapseOutput(output, isExpanded)).toBe(expected);
    });

    it('copies only text and stream from persisted output lines', () => {
      expect(copyOutputTextAndStream([{ text: 'line', stream: 'stdout', timestamp: 'ignored' }])).toEqual([
        { text: 'line', stream: 'stdout' },
      ]);
    });

    it('builds collapsed output with first and last previews', () => {
      const output = Array.from({ length: 21 }, (_, index) => ({ text: `line ${index}`, stream: 'stdout' }));

      expect(collapsedOutputLines(output, 'entry-1')).toEqual([
        { text: 'line 0', stream: 'stdout' },
        { text: 'line 1', stream: 'stdout' },
        { text: 'line 2', stream: 'stdout' },
        { text: '▸ 15 more lines — click to expand [entry-1]', stream: 'collapsed' },
        { text: 'line 18', stream: 'stdout' },
        { text: 'line 19', stream: 'stdout' },
        { text: 'line 20', stream: 'stdout' },
      ]);
    });

    it('builds visible entry output for trimmed, collapsed, and expanded entries', () => {
      const longOutput = Array.from({ length: 21 }, (_, index) => ({ text: `line ${index}`, stream: 'stdout' }));

      expect(sessionEntryToOutputLines(entry({ trimmed: true }), false)).toHaveLength(1);
      expect(visibleEntryOutputLines(entry({ output: longOutput }), false)).toHaveLength(7);
      expect(sessionEntryToOutputLines(entry({ output: longOutput }), true)).toHaveLength(23);
    });
  });

  it('escapes ampersands before angle brackets to avoid double-escaping', () => {
    expect(escapeHtml('1 < 2 & 3 > 0')).toBe('1 &lt; 2 &amp; 3 &gt; 0');
  });

  it('returns plain strings unchanged', () => {
    expect(escapeHtml('hello world')).toBe('hello world');
  });
});
