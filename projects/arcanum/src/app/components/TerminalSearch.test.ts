// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { highlightMatches } from './TerminalSearch';

describe('highlightMatches', () => {
  it('wraps matching text inside text nodes with mark tags', () => {
    const result = highlightMatches('<span>Deploy completed</span>', 'deploy', false);

    expect(result).toContain('<mark class="bg-[var(--arc-accent-gold)]/30 text-inherit rounded-sm">Deploy</mark>');
    expect(result).toBe('<span><mark class="bg-[var(--arc-accent-gold)]/30 text-inherit rounded-sm">Deploy</mark> completed</span>');
  });

  it('returns html unchanged when query is empty', () => {
    const html = '<span>Deploy completed</span>';

    expect(highlightMatches(html, '', false)).toBe(html);
  });

  it('honors case sensitivity when highlighting text nodes', () => {
    const html = '<span>Deploy deploy</span>';

    expect(highlightMatches(html, 'deploy', true)).toBe(
      '<span>Deploy <mark class="bg-[var(--arc-accent-gold)]/30 text-inherit rounded-sm">deploy</mark></span>',
    );
    expect(highlightMatches(html, 'deploy', false)).toBe(
      '<span><mark class="bg-[var(--arc-accent-gold)]/30 text-inherit rounded-sm">Deploy</mark> <mark class="bg-[var(--arc-accent-gold)]/30 text-inherit rounded-sm">deploy</mark></span>',
    );
  });
});
