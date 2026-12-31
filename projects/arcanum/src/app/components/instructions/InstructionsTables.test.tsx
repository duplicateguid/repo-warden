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
    ignoredOpen: false,
    onToggleIgnored: vi.fn(),
    ...fields,
  };
  render(<InstructionsTables {...props} />);
  return props;
};
const table = (name: string | RegExp) => screen.getByRole('table', { name });
const rows = (name: string) => within(table(new RegExp(`^${name}`))).getAllByRole('row').slice(1);

describe('InstructionsTables', () => {
  it('shows a user file with its tools, loading, tokens and findings', () => {
    show();
    const [main, style] = rows('Your instructions');
    expect(main).toHaveTextContent(/CLAUDE\.md.*~\/\.claude.*Always.*about 1,000.*Broken\+2: Weight/);
    expect(within(main).getByRole('img', { name: 'Claude' })).toHaveTextContent('C');
    expect(within(main).getByRole('img', { name: 'Copilot' })).toHaveTextContent('Co');
    expect(main).toHaveAttribute('aria-selected', 'true');
    expect(style).toHaveTextContent('Imported');
    expect(style).toHaveTextContent('~/.claude · link to /dots');
  });

  it('shows a repository with what it has, its sessions, tokens and findings', () => {
    show();
    const [kite, busy] = rows('Repositories');
    expect(kite).toHaveTextContent(/Kite.*CLAUDE\.md, go\.md.*1 session.*about 2,000.*Wrong tool\+1: Risk/);
    expect(within(kite).getByRole('img', { name: 'Wrong tool' })).toBeInTheDocument();
    expect(busy).toHaveTextContent(/Busy.*No instruction file.*9 sessions/);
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
    const homes = { claude: { found: false, dir: 'a' }, copilot: { found: false, dir: 'b' } };
    show({ kind, report: { ...TABLE_REPORT, homes, files: [], repos: [] } });
    expect(screen.getByText(files)).toBeInTheDocument();
    expect(screen.getByText(repos)).toBeInTheDocument();
  });

  it('heads each table with its counts', () => {
    show();
    expect(screen.getByRole('heading', { name: 'Your instructions (2 files)' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Repositories (4, 1 with findings)' })).toBeInTheDocument();
  });

  it('counts one user file in the singular', () => {
    show({ report: { ...TABLE_REPORT, files: [TABLE_REPORT.files[0]] } });
    expect(screen.getByRole('heading', { name: 'Your instructions (1 file)' })).toBeInTheDocument();
  });

  it.each([
    { tool: 'claude' as const, want: '~/.claude' },
    { tool: 'copilot' as const, want: '~/.copilot' },
  ])('says that the active tool, $tool, has no user instructions', ({ tool, want }) => {
    const homes = { ...TABLE_REPORT.homes, copilot: { found: true, dir: '~/.copilot' } };
    show({ report: { ...TABLE_REPORT, files: [], homes, activeTool: tool } });
    expect(rows('Your instructions').map((row) => row.textContent)).toEqual([
      expect.stringContaining(`No user instructions${want}`),
    ]);
    fireEvent.click(rows('Your instructions')[0]);
  });

  it('leaves out sessions where Claude is not set up', () => {
    show({ report: { ...TABLE_REPORT, homes: { claude: { found: false, dir: 'a' }, copilot: { found: true, dir: 'b' } } } });
    expect(screen.queryByRole('columnheader', { name: 'Last 30 days' })).toBeNull();
    expect(rows('Repositories')[0]).not.toHaveTextContent('session');
  });

  const bare = (repoId: string, sessions30d: number) => ({ repoId, fileIds: [], sessions30d, tokens: { claude: 2000, copilot: 0 }, partial: false });
  const bareReport = {
    ...TABLE_REPORT,
    repos: ['a', 'b', 'c', 'd'].map((id, index) => bare(id, 9 - index)),
    findings: ['a', 'b', 'c', 'd'].map((id) => ({ id: `m-${id}`, kind: 'missing' as const, fileId: '', repoId: id, text: '', tool: '' as const })),
  };

  it('stands one row for most repositories with no instruction file, and lists them on request', () => {
    const { onSelect } = show({ report: bareReport, repos: [], selected: null });
    expect(rows('Repositories')).toHaveLength(3);
    const more = screen.getByRole('button', { name: '2 more with no instruction file' });
    expect(rows('Repositories')[2]).toHaveTextContent('Sorted by sessions in the last 30 days');
    expect(rows('Repositories')[2]).toHaveTextContent('Missing ×2');
    fireEvent.click(rows('Repositories')[2]);
    expect(onSelect).not.toHaveBeenCalled();
    fireEvent.click(more);
    expect(rows('Repositories')).toHaveLength(5);
    fireEvent.click(screen.getByRole('button', { name: 'Show fewer' }));
    expect(rows('Repositories')).toHaveLength(3);
  });

  it.each([
    { name: 'under a chosen kind', kind: 'missing' as const, selected: null, want: 4 },
    { name: 'when the one left over is selected', kind: null, selected: 'd', want: 4 },
  ])('lists them all $name', ({ kind, selected, want }) => {
    show({ report: bareReport, repos: [], kind, selected });
    expect(rows('Repositories')).toHaveLength(want);
    expect(screen.queryByRole('button', { name: /more with no/ })).toBeNull();
  });

  it('says when there are no findings and no sessions to sort by', () => {
    const report = { ...bareReport, findings: [], homes: { claude: { found: false, dir: 'a' }, copilot: { found: true, dir: 'b' } } };
    show({ report, repos: [], selected: null });
    expect(screen.getByText('Sorted by name')).toBeInTheDocument();
  });
});
