import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import type { InstructionsReport } from '../../api/client';
import { FIXTURE_INSTRUCTIONS } from '../../skins/fixtureInstructions';
import { InstructionsTab, type InstructionsPaneProps, type InstructionsTablesProps } from './InstructionsTab';
import { headlineTool, noToolHome } from './instructionsSummary';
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
  it('says about how many tokens start a session, and when it looked', () => {
    show();
    expect(screen.getByText(/tokens of your instructions start every Claude session/)).toHaveTextContent('About 1,234 tokens');
    expect(screen.getByText(/^Checked /)).toBeInTheDocument();
  });

  it.each([
    { claude: true, says: 'About 9,100 tokens of your instructions start every Claude session' },
    { claude: false, says: 'About 42 tokens of your instructions start every Copilot session' },
  ])("reads the headline from the report: $says", ({ claude, says }) => {
    show(
      state({
        data: {
          ...FIXTURE_INSTRUCTIONS,
          homes: { claude: { found: claude, dir: 'a' }, copilot: { found: true, dir: 'b' } },
          alwaysLoadedTokens: { claude: 9100, copilot: 42 },
        },
      }),
    );
    expect(screen.getByText(/start every/)).toHaveTextContent(says);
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

  it('refreshes, and not again while it does', () => {
    const instructions = show();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh instruction files' }));
    expect(instructions.refresh).toHaveBeenCalledOnce();
  });

  it('draws its own tables and pane', () => {
    render(
      <MemoryRouter>
        <InstructionsTab instructions={state({ refreshing: true, error: 'stale' })} />
      </MemoryRouter>,
    );
    expect(screen.getByRole('button', { name: 'Refresh instruction files' })).toBeDisabled();
    expect(screen.getByRole('alert')).toHaveTextContent('stale');
    expect(screen.getByRole('table', { name: 'Your instructions' })).toBeInTheDocument();
    expect(screen.getByRole('table', { name: 'Repositories' })).toBeInTheDocument();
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
    { claude: true, copilot: true, tool: 'claude', none: false },
    { claude: false, copilot: true, tool: 'copilot', none: false },
    { claude: false, copilot: false, tool: 'claude', none: true },
  ])('with claude $claude and copilot $copilot', ({ claude, copilot, tool, none }) => {
    expect(headlineTool(homes(claude, copilot))).toBe(tool);
    expect(noToolHome(homes(claude, copilot))).toBe(none);
  });

  it('does not grey the page before there is a report', () => {
    expect(noToolHome(null)).toBe(false);
  });
});
