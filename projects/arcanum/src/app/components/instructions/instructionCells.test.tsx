import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { InstructionFinding, InstructionFindingKind } from '../../api/client';
import { FindingSummary } from './cells';
import { loadsLabel } from './instructionRows';
import { TABLE_REPORT } from './tableFixture';
import { Tokens } from './tableCells';

const found = (kind: InstructionFindingKind, id: string): InstructionFinding => ({ id, kind, fileId: '', repoId: '', tool: '' as const, text: '' });

describe('FindingSummary', () => {
  it('says nothing with no finding', () => {
    const { container } = render(<FindingSummary findings={[]} />);
    expect(container).toHaveTextContent('–');
  });

  it('counts one kind without a remainder', () => {
    const { container } = render(<FindingSummary findings={[found('missing', 'a'), found('missing', 'b')]} />);
    expect(container).toHaveTextContent('Missing ×2');
    expect(screen.queryByText(/^\+/)).toBeNull();
  });
});

describe('loadsLabel', () => {
  const [file] = TABLE_REPORT.files;
  it.each([
    { loads: 'paths' as const, patterns: ['a'], want: '1 path pattern' },
    { loads: 'paths' as const, patterns: ['a', 'b', 'c'], want: '3 path patterns' },
    { loads: 'paths' as const, patterns: [], want: 'For paths' },
    { loads: 'local' as const, patterns: [], want: 'Local' },
  ])('says $want', ({ loads, patterns, want }) => {
    expect(loadsLabel({ ...file, loads, patterns })).toBe(want);
  });
});

describe('Tokens', () => {
  it('shows an approximate figure and reads it out as such', () => {
    render(<Tokens tokens={1450} />);
    expect(screen.getByText('~1,450')).toHaveAttribute('aria-hidden', 'true');
    expect(screen.getByText('about 1,450')).toHaveClass('sr-only');
  });
});
