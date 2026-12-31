import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { InstructionsTablesProps } from '../../views/familiars/InstructionsTab';
import { InstructionsTables } from './InstructionsTables';
import { TABLE_REPORT, TABLE_REPOS } from './tableFixture';

const show = (fields: Partial<InstructionsTablesProps> = {}) => {
  const props = {
    report: TABLE_REPORT,
    repos: TABLE_REPOS,
    kind: null,
    selected: 'main',
    onSelect: vi.fn(),
    onOpenFile: vi.fn(),
    ...fields,
  };
  render(<InstructionsTables {...props} />);
  return props;
};
const table = (name: string) => screen.getByRole('table', { name });
const rows = (name: string) => within(table(name)).getAllByRole('row').slice(1);

describe('InstructionsTables', () => {
  it('shows a user file with its tools, loading, tokens and findings', () => {
    show();
    const [main, style] = rows('Your instructions');
    expect(main).toHaveTextContent(/Claude.*Copilot.*CLAUDE\.md.*~\/\.claude.*Always.*about 1,000.*Broken.*Weight ×2/);
    expect(main).toHaveAttribute('aria-selected', 'true');
    expect(style).toHaveTextContent('Imported');
  });

  it('shows a repository with what it has, its sessions, tokens and findings', () => {
    show();
    const [kite, busy] = rows('Repositories');
    expect(kite).toHaveTextContent(/Kite.*CLAUDE\.md, go\.md.*1.*about 2,000.*Wrong tool.*Risk/);
    expect(within(kite).getByRole('img', { name: 'Wrong tool' })).toBeInTheDocument();
    expect(busy).toHaveTextContent(/Busy.*No instruction files.*9/);
  });

  it('selects a row by click, and opens a file by its name without selecting', () => {
    const { onSelect, onOpenFile } = show();
    fireEvent.click(rows('Repositories')[1]);
    expect(onSelect).toHaveBeenLastCalledWith('busy');
    fireEvent.click(within(table('Your instructions')).getByRole('button', { name: 'style.md' }));
    expect(onOpenFile).toHaveBeenCalledWith('style');
    expect(onSelect).toHaveBeenCalledOnce();
  });

  it.each([
    { key: 'ArrowDown', from: 0, want: 'style' },
    { key: 'ArrowUp', from: 1, want: 'main' },
    { key: 'Enter', from: 1, want: 'style' },
    { key: ' ', from: 1, want: 'style' },
  ])('selects $want on $key', ({ key, from, want }) => {
    const { onSelect } = show();
    fireEvent.keyDown(rows('Your instructions')[from], { key });
    expect(onSelect).toHaveBeenCalledWith(want);
  });

  it.each([
    { name: 'past the last row', key: 'ArrowDown', row: 1, ctrlKey: false },
    { name: 'with a modifier', key: 'Enter', row: 0, ctrlKey: true },
    { name: 'another key', key: 'a', row: 0, ctrlKey: false },
  ])('ignores a key $name', ({ key, row, ctrlKey }) => {
    const { onSelect } = show();
    fireEvent.keyDown(rows('Your instructions')[row], { key, ctrlKey });
    expect(onSelect).not.toHaveBeenCalled();
  });

  it('keeps one row of each table in the tab order', () => {
    show({ selected: 'busy' });
    expect(rows('Your instructions').map((row) => row.tabIndex)).toEqual([0, -1]);
    expect(rows('Repositories').map((row) => row.tabIndex)).toEqual([-1, 0, -1, -1]);
  });

  it('shows only the findings of the chosen kind and the rows that have them', () => {
    show({ kind: 'broken' });
    expect(rows('Your instructions')).toHaveLength(1);
    expect(rows('Your instructions')[0]).not.toHaveTextContent('Weight');
    expect(screen.getByText('No repository has this finding')).toBeInTheDocument();
  });

  it.each([
    { kind: null, files: 'No instruction files of your own', repos: 'No repositories' },
    { kind: 'drift' as const, files: 'None of your files has this finding', repos: 'No repository has this finding' },
  ])('says why a table is empty under $kind', ({ kind, files, repos }) => {
    show({ kind, report: { ...TABLE_REPORT, files: [], repos: [] } });
    expect(screen.getByText(files)).toBeInTheDocument();
    expect(screen.getByText(repos)).toBeInTheDocument();
  });
});
