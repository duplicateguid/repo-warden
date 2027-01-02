import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api, type InstructionsReport } from '../../api/client';
import { FIXTURE_INSTRUCTIONS } from '../../skins/fixtureInstructions';
import { InstructionsTab, type InstructionsPaneProps, type InstructionsTablesProps } from './InstructionsTab';
import { noToolHome } from './instructionsSummary';
import type { InstructionsState } from './useInstructions';

vi.mock('../../components/instructions/SetupStrip', () => ({
  SetupStrip: ({ checkedAt }: { checkedAt: string }) => <output data-testid="setup">{checkedAt}</output>,
}));
vi.mock('../../components/instructions/KindFilter', () => ({
  KindFilter: ({ onSelect }: { onSelect: (kind: 'drift') => void }) => <button onClick={() => onSelect('drift')}>choose drift</button>,
}));

const state = (fields: Partial<InstructionsState> = {}): InstructionsState => ({
  data: FIXTURE_INSTRUCTIONS,
  loading: false,
  error: '',
  refreshing: false,
  reload: vi.fn(),
  refresh: vi.fn().mockResolvedValue(undefined),
  ...fields,
});

const Tables = ({ kind, selected, onSelect, onOpenFile }: InstructionsTablesProps) => (
  <div>
    tables {kind ?? 'all'} {selected ?? 'none'}
    <button onClick={() => onSelect('repo-kite')}>select</button>
    <button onClick={() => onOpenFile('file-main')}>open</button>
  </div>
);
const Pane = ({ selected, className }: InstructionsPaneProps) => <aside className={className}>pane {selected ?? 'none'}</aside>;

const Search = () => <span data-testid="search">{useLocation().search}</span>;

const show = (instructions = state(), url = '/familiars?tab=instructions') => {
  render(
    <MemoryRouter initialEntries={[url]}>
      <InstructionsTab instructions={instructions} Tables={Tables} Pane={Pane} />
      <Search />
    </MemoryRouter>,
  );
  return instructions;
};
const url = () => screen.getByTestId('search').textContent;

describe('InstructionsTab', () => {
  beforeEach(() => {
    vi.spyOn(api, 'getInstructionPass').mockResolvedValue({});
    vi.spyOn(api, 'listInstructionProposals').mockResolvedValue({ proposals: [], undoLost: [], dropped: [], agentRepoIds: [] });
  });

  const headline = () => screen.getByText(/of your instructions start every/).closest('p');

  it('says about how many tokens start a session', () => {
    show();
    expect(headline()).toHaveTextContent('about 1,234 tokensof your instructions start every Claude session');
  });

  it.each([
    { claude: true, says: 'about 9,100 tokensof your instructions start every Claude session' },
    { claude: false, says: 'about 42 tokensof your instructions start every Copilot session' },
  ])("reads the headline from the report: $says", ({ claude, says }) => {
    show(
      state({
        data: {
          ...FIXTURE_INSTRUCTIONS,
          homes: { claude: { found: claude, dir: 'a' }, copilot: { found: true, dir: 'b' } },
          activeTool: claude ? 'claude' : 'copilot',
          alwaysLoadedTokens: { claude: 9100, copilot: 42 },
          weightBudgetTokens: 8000,
        },
      }),
    );
    expect(headline()).toHaveTextContent(says);
  });

  const both: InstructionsReport = {
    ...FIXTURE_INSTRUCTIONS,
    homes: { claude: { found: true, dir: 'a' }, copilot: { found: true, dir: 'b' } },
  };

  it.each([
    { data: both, shown: true },
    { data: FIXTURE_INSTRUCTIONS, shown: false },
  ])('names the agent it is shown for only where both tools are set up: $shown', ({ data, shown }) => {
    show(state({ data }));
    expect(headline()?.textContent?.includes('Shown for Claude, the agent Arcanum is set to use')).toBe(shown);
    const link = screen.queryByRole('link', { name: 'change the agent in Settings' });
    expect(link?.getAttribute('href') ?? null).toBe(shown ? '/settings' : null);
  });

  it('leaves the other tool\'s findings out of the tables', () => {
    const findings = [{ ...FIXTURE_INSTRUCTIONS.findings[1], tool: 'copilot' as const }];
    const Counting = ({ report }: InstructionsTablesProps) => <div>findings {report.findings.length}</div>;
    render(
      <MemoryRouter>
        <InstructionsTab instructions={state({ data: { ...both, findings } })} Tables={Counting} Pane={Pane} />
      </MemoryRouter>,
    );
    expect(screen.getByText('findings 0')).toBeInTheDocument();
  });

  it('keeps whether the ignored files are listed in the address', () => {
    const Toggling = ({ ignoredOpen, onToggleIgnored }: InstructionsTablesProps) => (
      <button onClick={onToggleIgnored}>ignored {String(ignoredOpen)}</button>
    );
    render(
      <MemoryRouter initialEntries={['/familiars?tab=instructions']}>
        <InstructionsTab instructions={state()} Tables={Toggling} Pane={Pane} />
        <Search />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'ignored false' }));
    expect(url()).toBe('?tab=instructions&ignored=1');
    fireEvent.click(screen.getByRole('button', { name: 'ignored true' }));
    expect(url()).toBe('?tab=instructions');
  });

  it('writes the filter, the selection and the open file to the address', () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'choose drift' }));
    fireEvent.click(screen.getByRole('button', { name: 'select' }));
    expect(screen.getByText(/tables drift repo-kite/)).toBeInTheDocument();
    expect(screen.getByText('pane repo-kite')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'open' }));
    expect(url()).toBe('?tab=instructions&kind=drift&sel=repo-kite&file=file-main');
  });

  it('draws its own tables and pane', () => {
    render(
      <MemoryRouter>
        <InstructionsTab instructions={state({ error: 'stale' })} />
      </MemoryRouter>,
    );
    expect(screen.getByRole('alert')).toHaveTextContent('stale');
    expect(screen.getByRole('table', { name: /^Your instructions/ })).toBeInTheDocument();
    expect(screen.getByRole('table', { name: /^Repositories/ })).toBeInTheDocument();
    expect(screen.getByRole('complementary', { name: 'Instruction details' })).toBeInTheDocument();
  });

  it('says it is reading before there is a report', () => {
    show(state({ data: null, loading: true }));
    expect(screen.getByText('Reading instruction files…')).toBeInTheDocument();
  });

  it('says why there is no report, and retries', () => {
    const instructions = show(state({ data: null, error: 'boom' }));
    expect(screen.getByRole('alert')).toHaveTextContent('boom');
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(instructions.reload).toHaveBeenCalledOnce();
  });
});

describe('instructions summary', () => {
  const homes = (claude: boolean, copilot: boolean): InstructionsReport => ({
    ...FIXTURE_INSTRUCTIONS,
    homes: { claude: { found: claude, dir: 'a' }, copilot: { found: copilot, dir: 'b' } },
  });

  it.each([
    { claude: true, copilot: true, none: false },
    { claude: false, copilot: true, none: false },
    { claude: false, copilot: false, none: true },
  ])('with claude $claude and copilot $copilot', ({ claude, copilot, none }) => {
    expect(noToolHome(homes(claude, copilot))).toBe(none);
  });

  it('does not grey the page before there is a report', () => {
    expect(noToolHome(null)).toBe(false);
  });
});
