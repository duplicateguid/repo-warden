import { idleActions } from './passFixtures';
import { fireEvent, render, screen, within } from '@testing-library/react';
import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import type { InstructionFile, InstructionsReport } from '../../api/client';
import { readerLoads } from './IgnoredSection';
import { activeReport, isIgnored, shownSelection, toolsWithoutUserFiles, userFileRows } from './instructionRows';
import { InstructionsDetails } from './InstructionsDetails';
import { InstructionsTables } from './InstructionsTables';
import { TABLE_REPORT, TABLE_REPOS } from './tableFixture';

const [base] = TABLE_REPORT.files;
const copilot = (id: string, name: string, fields: Partial<InstructionFile> = {}): InstructionFile => ({
  ...base,
  id,
  name,
  tools: ['copilot'],
  repoId: '',
  loads: 'always',
  tokens: 300,
  ...fields,
});

const REPORT: InstructionsReport = {
  ...TABLE_REPORT,
  homes: { claude: { found: true, dir: '~/.claude' }, copilot: { found: true, dir: '~/.copilot' } },
  files: [
    ...TABLE_REPORT.files,
    copilot('co-b', 'b.instructions.md'),
    copilot('co-a', 'a.instructions.md', { loads: 'paths', patterns: ['**/*.go'] }),
    copilot('co-repo', 'copilot-instructions.md', { repoId: 'kite' }),
  ],
  repos: TABLE_REPORT.repos.map((repo) =>
    repo.repoId === 'kite' ? { ...repo, fileIds: [...repo.fileIds, 'co-repo'] } : repo,
  ),
};

const ONE_HOME: InstructionsReport = { ...REPORT, homes: { ...REPORT.homes, copilot: { found: false, dir: 'b' } } };

describe('ignored files', () => {
  it.each([
    { name: 'the other tool only', report: REPORT, tools: ['copilot'] as const, want: true },
    { name: 'the active tool too', report: REPORT, tools: ['claude', 'copilot'] as const, want: false },
    { name: 'no tool', report: REPORT, tools: [] as const, want: false },
    { name: 'one home only', report: ONE_HOME, tools: ['copilot'] as const, want: false },
  ])('counts a file read by $name as ignored: $want', ({ report, tools, want }) => {
    expect(isIgnored(report, { ...base, tools: [...tools] })).toBe(want);
  });

  it('keeps only the findings of the active tool and of either', () => {
    const findings = [
      { ...TABLE_REPORT.findings[0], id: 'either', tool: '' as const },
      { ...TABLE_REPORT.findings[0], id: 'mine', tool: 'claude' as const },
      { ...TABLE_REPORT.findings[0], id: 'theirs', tool: 'copilot' as const },
    ];
    expect(activeReport({ ...REPORT, findings }).findings.map(({ id }) => id)).toEqual(['either', 'mine']);
  });

  it('leaves them out of the user rows, and names only the active tool as without files', () => {
    expect(userFileRows(REPORT, null).map(({ file }) => file.id)).toEqual(['main', 'style']);
    const none = { ...REPORT, files: [] };
    expect(toolsWithoutUserFiles(none)).toEqual(['claude']);
    expect(toolsWithoutUserFiles({ ...ONE_HOME, files: [] })).toEqual(['claude']);
  });

  it.each([
    { open: true, want: 'co-a' },
    { open: false, want: 'main' },
  ])('keeps an ignored file selected only while the section is open: $open', ({ open, want }) => {
    expect(shownSelection(REPORT, TABLE_REPOS, null, 'co-a', open)).toBe(want);
  });

  it('says who reads an ignored file, and when', () => {
    expect(readerLoads(copilot('x', 'x'), 'claude')).toBe('Copilot: always');
    expect(readerLoads(copilot('x', 'x', { tools: ['claude'], loads: 'paths', patterns: ['a', 'b'] }), 'copilot')).toBe(
      'Claude: 2 path patterns',
    );
  });
});

function Tables({ report = REPORT, kind = null }: Readonly<{ report?: InstructionsReport; kind?: 'broken' | null }>) {
  const [open, setOpen] = useState(false);
  return (
    <InstructionsTables
      report={report}
      repos={TABLE_REPOS}
      kind={kind}
      selected={null}
      onSelect={vi.fn()}
      onOpenFile={vi.fn()}
      ignoredOpen={open}
      onToggleIgnored={() => setOpen(!open)}
    />
  );
}

const userTable = () => screen.getByRole('table', { name: /^Your instructions/ });
const toggle = () => screen.queryByRole('button', { name: /^.?Ignored by/ });

describe('the ignored section of the table', () => {
  it('is closed to begin with, under a heading that counts the files read', () => {
    render(<Tables />);
    expect(screen.getByRole('heading', { name: 'Your instructions (2 files read by Claude)' })).toBeInTheDocument();
    expect(toggle()).toHaveAttribute('aria-expanded', 'false');
    expect(toggle()).toHaveTextContent(
      'Ignored by Claude2 files · about 600 tokensOnly Copilot reads these. They cost a Claude session nothing.',
    );
    expect(toggle()?.closest('td')).toHaveAttribute('colspan', '5');
    expect(userTable()).not.toHaveTextContent('a.instructions.md');
  });

  it('lists the ignored files by name when opened, with no findings', () => {
    render(<Tables />);
    fireEvent.click(toggle() as HTMLElement);
    expect(toggle()).toHaveAttribute('aria-expanded', 'true');
    const rows = within(userTable()).getAllByRole('row').slice(-2);
    expect(rows[0]).toHaveTextContent(/a\.instructions\.md.*Copilot: 1 path pattern.*about 300.*–/);
    expect(rows[1]).toHaveTextContent(/b\.instructions\.md.*Copilot: always/);
    expect(rows[0]).toHaveAttribute('tabindex', '-1');
  });

  it.each([
    { name: 'with one tool set up', report: ONE_HOME, kind: null },
    { name: 'under a chosen kind', report: REPORT, kind: 'broken' as const },
  ])('is not there $name', ({ report, kind }) => {
    render(<Tables report={report} kind={kind} />);
    expect(toggle()).not.toBeInTheDocument();
  });

  it('shows the active tool\'s tokens for a repository', () => {
    const repos = REPORT.repos.map((repo) => ({ ...repo, tokens: { claude: 2000, copilot: 750 } }));
    render(<Tables report={{ ...REPORT, activeTool: 'copilot', repos }} />);
    const table = screen.getByRole('table', { name: /^Repositories/ });
    expect(table).toHaveTextContent('about 750');
    expect(table).not.toHaveTextContent('about 2,000');
  });
});

describe('the ignored section of the pane', () => {
  const show = (ignoredOpen: boolean, report = REPORT) => {
    const onToggleIgnored = vi.fn();
    render(
      <InstructionsDetails
        report={report}
        repos={TABLE_REPOS}
        selected="kite"
        onOpenFile={vi.fn()}
        ignoredOpen={ignoredOpen}
        onToggleIgnored={onToggleIgnored}
        actions={idleActions()}
        className=""
      />,
    );
    return onToggleIgnored;
  };
  const files = () => screen.getByRole('region', { name: 'Files' });

  it('keeps the ignored files under a closed heading', () => {
    const onToggle = show(false);
    expect(files()).not.toHaveTextContent('copilot-instructions.md');
    expect(screen.getByRole('region', { name: 'A session here starts with' })).not.toHaveTextContent('Copilot');
    fireEvent.click(toggle() as HTMLElement);
    expect(onToggle).toHaveBeenCalledOnce();
  });

  it('lists them when open', () => {
    show(true);
    expect(files()).toHaveTextContent(/copilot-instructions\.md.*Copilot: always, about 300 tokens/);
  });

  it('has no section with one tool set up', () => {
    show(false, ONE_HOME);
    expect(toggle()).not.toBeInTheDocument();
    expect(files()).toHaveTextContent('copilot-instructions.md');
  });
});
