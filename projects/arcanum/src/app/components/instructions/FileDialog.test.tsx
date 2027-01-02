import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { usePageEscape } from '../../hooks/useEscapeToHome';
import { InstructionsTab } from '../../views/familiars/InstructionsTab';
import { BODY_LABEL, CLOSE_LABEL, FileDialog, LOADING_CONTENT, TRUNCATED_NOTE, UNLISTED_TITLE } from './FileDialog';
import { TIGHTEN_LABEL } from './PassActions';
import { idleActions, passFixture, passState } from './passFixtures';
import { TABLE_REPORT, TABLE_REPOS } from './tableFixture';

const mocks = vi.hoisted(() => ({ get: vi.fn(), open: vi.fn() }));
vi.mock('../../api/client', async (load) => {
  const actual = await load<typeof import('../../api/client')>();
  return { ...actual, api: { ...actual.api, getInstructionFile: mocks.get, openInstructionFile: mocks.open } };
});
vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const CONTENT = '---\npaths: "**/*.go"\n---\n# Planning\n\nSome **bold** text.';

const show = (fileId: string | null, onClose = vi.fn()) => {
  render(<FileDialog files={TABLE_REPORT.files} fileId={fileId} onClose={onClose} />);
  return onClose;
};
const body = () => screen.getByRole('region', { name: BODY_LABEL });

describe('FileDialog', () => {
  beforeEach(() => {
    mocks.get.mockResolvedValue({ content: CONTENT, truncated: false });
    mocks.open.mockResolvedValue({ editor: 'code' });
  });
  afterEach(() => vi.resetAllMocks());

  it('is closed while no file is named', () => {
    show(null);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(mocks.get).not.toHaveBeenCalled();
  });

  it('renders the file without its frontmatter, and shows the source on request', async () => {
    show('main');
    expect(body()).toHaveTextContent(LOADING_CONTENT);
    expect(await screen.findByRole('heading', { name: 'Planning' })).toBeInTheDocument();
    expect(body()).not.toHaveTextContent('paths:');
    fireEvent.click(screen.getByRole('button', { name: 'Source' }));
    expect(body().querySelector('pre')?.textContent).toBe(CONTENT);
    expect(screen.getByRole('button', { name: 'Source' })).toHaveAttribute('aria-pressed', 'true');
    fireEvent.click(screen.getByRole('button', { name: 'Rendered' }));
    expect(screen.getByRole('heading', { name: 'Planning' })).toBeInTheDocument();
  });

  it.each([
    { id: 'main', has: ['CLAUDE.md', 'loads always', 'tokens'], lacks: ['This file is a link'] },
    { id: 'style', has: ['style.md', 'loads imported', 'This file is a link', '/dots/style.md'], lacks: ['changed'] },
    { id: 'kite-go', has: ['go.md', 'loads for paths: **/*.go'], lacks: ['This file is a link'] },
  ])('gives the facts of $id', async ({ id, has, lacks }) => {
    show(id);
    await screen.findByRole('heading', { name: 'Planning' });
    const dialog = screen.getByRole('dialog');
    has.forEach((text) => expect(dialog).toHaveTextContent(text));
    lacks.forEach((text) => expect(dialog).not.toHaveTextContent(text));
  });

  it('runs no HTML, loads no image and links only to the web', async () => {
    const content = [
      '<script>window.pwned = 1</script>',
      '<img src=x onerror=alert(1)>',
      '![pixel](https://example.com/p.png) ![](/api/x)',
      '[web](https://example.com/) [bad](javascript:alert(1)) [relative](docs/a.md) [other](//example.com)',
    ].join('\n\n');
    mocks.get.mockResolvedValue({ content, truncated: false });
    show('main');
    await screen.findByRole('link', { name: 'web' });
    expect(body().querySelector('script, img, iframe')).toBeNull();
    expect(body()).toHaveTextContent('[image: pixel] [image]');
    const links = within(body()).getAllByRole('link');
    expect(links).toHaveLength(1);
    expect(links[0]).toHaveAttribute('target', '_blank');
    expect(links[0]).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('says when the content was cut', async () => {
    mocks.get.mockResolvedValue({ content: 'start', truncated: true });
    show('main');
    expect(await screen.findByText(TRUNCATED_NOTE)).toBeInTheDocument();
  });

  it.each([
    { id: 'main', message: 'instruction file was replaced since it was listed', title: 'CLAUDE.md' },
    { id: 'gone', message: 'instruction file not found', title: UNLISTED_TITLE },
  ])('shows why $id cannot be read', async ({ id, message, title }) => {
    mocks.get.mockRejectedValue(new Error(message));
    show(id);
    expect(await screen.findByRole('alert')).toHaveTextContent(message);
    expect(screen.getByRole('dialog', { name: title })).toBeInTheDocument();
  });

  it('reads again on return to the window, only after opening in the editor', async () => {
    show('main');
    await screen.findByRole('heading', { name: 'Planning' });
    act(() => void window.dispatchEvent(new Event('focus')));
    expect(mocks.get).toHaveBeenCalledTimes(1);
    mocks.get.mockResolvedValue({ content: '# Edited', truncated: false });
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Open in editor' })));
    expect(mocks.open).toHaveBeenCalledWith('main');
    act(() => void window.dispatchEvent(new Event('focus')));
    expect(await screen.findByRole('heading', { name: 'Edited' })).toBeInTheDocument();
    expect(mocks.get).toHaveBeenCalledTimes(2);
  });

  it('offers to shorten a long file, of the user or of a repository', async () => {
    const actions = idleActions();
    const files = TABLE_REPORT.files.map((file) => (file.id === 'style' ? { ...file, tokens: 500 } : file));
    const shorten = { report: { ...TABLE_REPORT, files }, actions };
    const dialog = (fileId: string) => <FileDialog files={files} fileId={fileId} onClose={vi.fn()} shorten={shorten} />;
    const { rerender } = render(dialog('style'));
    await screen.findByRole('heading', { name: 'Planning' });
    expect(screen.queryByRole('button', { name: TIGHTEN_LABEL })).toBeNull();
    for (const id of ['main', 'kite-main']) {
      rerender(dialog(id));
      await act(async () => void fireEvent.click(screen.getByRole('button', { name: TIGHTEN_LABEL })));
      expect(actions.pass.start).toHaveBeenLastCalledWith(id);
    }
  });

  it.each([
    { fileId: 'main', shown: true },
    { fileId: 'style', shown: false },
  ])('follows the pass that shortens $fileId: $shown', async ({ fileId, shown }) => {
    const actions = { ...idleActions(), pass: passState({ pass: passFixture({ fileId }), running: true }) };
    render(<FileDialog files={TABLE_REPORT.files} fileId="main" onClose={vi.fn()} shorten={{ report: TABLE_REPORT, actions }} />);
    await screen.findByRole('heading', { name: 'Planning' });
    expect(screen.queryByText('Shortening CLAUDE.md with Claude') !== null).toBe(shown);
    expect(screen.getByRole('button', { name: TIGHTEN_LABEL })).toBeDisabled();
  });

  it('closes on the x button', async () => {
    const onClose = show('main');
    // By title: jsdom applies no CSS, so the primitive's hidden button is there too.
    fireEvent.click(screen.getByTitle(CLOSE_LABEL));
    expect(onClose).toHaveBeenCalledOnce();
    await screen.findByRole('heading', { name: 'Planning' });
  });
});

describe('FileDialog on the tab', () => {
  const escaped = vi.fn();
  const Page = () => {
    usePageEscape(true, escaped);
    const instructions = {
      data: TABLE_REPORT,
      loading: false,
      error: '',
      refreshing: false,
      reload: vi.fn(),
      refresh: vi.fn(),
    };
    return <InstructionsTab instructions={instructions} repos={TABLE_REPOS} />;
  };
  const Search = () => <span data-testid="search">{useLocation().search}</span>;
  const showPage = (url = '/familiars?tab=instructions') =>
    render(
      <MemoryRouter initialEntries={[url]}>
        <Page />
        <Search />
      </MemoryRouter>,
    );
  const buttons = () => Array.from(document.querySelectorAll<HTMLElement>('[data-file="main"]'));

  beforeEach(() => mocks.get.mockResolvedValue({ content: 'text', truncated: false }));
  afterEach(() => vi.resetAllMocks());

  it('closes on Escape, keeps it from the page and returns focus to the opener', async () => {
    showPage();
    const opener = buttons().at(-1)!;
    opener.focus();
    fireEvent.click(opener);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(opener).toHaveFocus());
    expect(escaped).not.toHaveBeenCalled();
    expect(screen.getByTestId('search')).not.toHaveTextContent('file=');
  });

  it('focuses the file in the table when nothing opened the dialog', async () => {
    showPage('/familiars?tab=instructions&file=main');
    await screen.findByText('text');
    // By title: jsdom applies no CSS, so the primitive's hidden button is there too.
    fireEvent.click(screen.getByTitle(CLOSE_LABEL));
    await waitFor(() => expect(buttons()[0]).toHaveFocus());
  });
});
