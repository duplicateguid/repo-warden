/** The tab with its real pane and dialogs: shortening a file, what Back closes, and the pane's place. */
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api, type InstructionProposalDetail } from '../../api/client';
import { CLOSE_LABEL } from '../../components/instructions/FileDialog';
import { DETAILS_LABEL } from '../../components/instructions/InstructionsDetails';
import { TIGHTEN_LABEL } from '../../components/instructions/PassActions';
import { passFixture, proposalFixture } from '../../components/instructions/passFixtures';
import { REVIEW_LABEL } from '../../components/instructions/Proposals';
import { TABLE_REPORT, TABLE_REPOS } from '../../components/instructions/tableFixture';
import { InstructionsTab } from './InstructionsTab';
import type { InstructionsState } from './useInstructions';

vi.mock('../../components/instructions/SetupStrip', () => ({ SetupStrip: () => null }));

const BEFORE = '/before';
const TAB = '/familiars?tab=instructions';
const KITE = `${TAB}&sel=kite`;

const draft = proposalFixture({ id: 'p1', repoId: 'kite', fileId: 'kite-main' });
const detail: InstructionProposalDetail = { ...draft, changes: [], stale: false, problem: '' };
const instructions: InstructionsState = {
  data: TABLE_REPORT,
  loading: false,
  error: '',
  refreshing: false,
  reload: vi.fn(),
  refresh: vi.fn().mockResolvedValue(undefined),
};

function Page() {
  const navigate = useNavigate();
  const { pathname, search } = useLocation();
  return (
    <>
      <span data-testid="url">{`${pathname}${search}`}</span>
      <button type="button" onClick={() => navigate(-1)}>back</button>
      {pathname !== BEFORE && <InstructionsTab instructions={instructions} repos={TABLE_REPOS} />}
    </>
  );
}

const show = (at: string) =>
  act(async () => {
    render(
      <MemoryRouter initialEntries={[BEFORE, at]} initialIndex={1}>
        <Page />
      </MemoryRouter>,
    );
  });
const url = () => screen.getByTestId('url').textContent;
const pane = () => screen.getByRole('complementary', { name: DETAILS_LABEL });
// Everything behind an open dialog is hidden from the accessibility tree.
const back = () => act(async () => void fireEvent.click(screen.getByText('back')));

const openers = [
  {
    what: 'the file viewer',
    open: () => within(pane()).getByRole('button', { name: 'CLAUDE.md' }),
    opened: `${KITE}&file=kite-main`,
  },
  { what: 'a proposal', open: () => screen.getByRole('button', { name: REVIEW_LABEL }), opened: `${KITE}&proposal=p1` },
];

describe('InstructionsTab with its dialogs', () => {
  const start = vi.spyOn(api, 'startInstructionPass');
  beforeEach(() => {
    vi.spyOn(api, 'getInstructionPass').mockResolvedValue({});
    vi.spyOn(api, 'getInstructionFile').mockResolvedValue({ content: 'text', truncated: false });
    vi.spyOn(api, 'getInstructionProposal').mockResolvedValue(detail);
    vi.spyOn(api, 'listInstructionProposals').mockResolvedValue({ proposals: [draft], undoLost: [], dropped: [], agentRepoIds: [] });
    start.mockReset().mockResolvedValue({ pass: passFixture({ fileId: 'kite-main', repoId: 'kite' }) });
  });

  describe.each(openers)('$what', ({ open, opened }) => {
    const openIt = async () => {
      await show(KITE);
      await act(async () => void fireEvent.click(open()));
      expect(screen.getByRole('dialog')).toBeInTheDocument();
      expect(url()).toBe(opened);
    };

    it('is closed by Back, which stays on the tab', async () => {
      await openIt();
      await back();
      expect(screen.queryByRole('dialog')).toBeNull();
      expect(url()).toBe(KITE);
    });

    it.each([
      { by: 'Escape', close: () => fireEvent.keyDown(document.activeElement!, { key: 'Escape' }) },
      // By title: jsdom applies no CSS, so the primitive's hidden button is there too.
      { by: 'the x', close: () => fireEvent.click(screen.getByTitle(CLOSE_LABEL)) },
    ])('is closed by $by, so that Back then leaves the tab', async ({ close }) => {
      await openIt();
      await act(async () => void close());
      await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
      expect(url()).toBe(KITE);
      await back();
      expect(url()).toBe(BEFORE);
    });
  });

  it('selects the repository of a proposal, and keeps it selected after', async () => {
    await show(`${TAB}&sel=main`);
    await act(async () => void fireEvent.click(screen.getByRole('button', { name: REVIEW_LABEL })));
    await back();
    expect(url()).toBe(KITE);
    expect(within(pane()).getByRole('heading', { name: 'Kite' })).toBeInTheDocument();
  });

  it("shortens a repository's file from the pane", async () => {
    await show(KITE);
    const files = within(pane()).getByRole('region', { name: 'Files' });
    await act(async () => void fireEvent.click(within(files).getAllByRole('button', { name: TIGHTEN_LABEL })[0]));
    expect(start).toHaveBeenCalledWith('kite-main');
    expect(pane()).toHaveTextContent('Shortening CLAUDE.md with Claude');
  });

  it("shortens a repository's file from the viewer, and follows it there", async () => {
    await show(`${KITE}&file=kite-main`);
    const dialog = screen.getByRole('dialog');
    await act(async () => void fireEvent.click(within(dialog).getByRole('button', { name: TIGHTEN_LABEL })));
    expect(start).toHaveBeenCalledWith('kite-main');
    expect(dialog).toHaveTextContent('Shortening CLAUDE.md with Claude');
    expect(within(dialog).getByRole('button', { name: TIGHTEN_LABEL })).toBeDisabled();
  });

  // jsdom lays nothing out: these are the classes that place the pane.
  it('has its pane beside the tables, and below them in a narrow window', async () => {
    await show(KITE);
    expect(pane()).toHaveClass('w-[340px]', 'max-[900px]:w-full', 'sticky', 'max-[900px]:top-auto', 'max-[900px]:-bottom-3');
    expect(pane().parentElement).toHaveClass('flex', 'max-[900px]:flex-col');
    expect(pane().previousElementSibling).toContainElement(screen.getByRole('table', { name: /^Repositories/ }));
  });
});
