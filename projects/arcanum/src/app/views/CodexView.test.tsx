import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { CodexPanel, CodexView } from './CodexView';
import type { Cantrip } from '../api/client';

const apiMock = vi.hoisted(() => ({
  listRunes: vi.fn(),
  listAspects: vi.fn(),
  getCantrips: vi.fn(),
}));

const requestMock = vi.hoisted(() => vi.fn());
const confirmMock = vi.hoisted(() => vi.fn());
const toastMock = vi.hoisted(() => ({
  error: vi.fn(),
  success: vi.fn(),
}));

vi.mock('../api/client', () => ({
  api: apiMock,
  request: requestMock,
}));

const skinMock = vi.hoisted(() => ({ id: 'ledger' }));

vi.mock('../skins/useSkin', async () => {
  const { resolveSkin } = await vi.importActual<typeof import('../skins/registry')>('../skins/registry');
  return { useSkin: () => resolveSkin(skinMock.id) };
});

vi.mock('../shell/ShellContext', () => ({
  useTopbar: () => {},
}));


vi.mock('@loom/ui/tabs', async () => {
  const React = await vi.importActual<typeof import('react')>('react');
  type TabsContextValue = { value: string; setValue: (value: string) => void };
  const TabsContext = React.createContext<TabsContextValue | null>(null);
  const useTabs = () => {
    const ctx = React.useContext(TabsContext);
    if (!ctx) throw new Error('Tabs components must be rendered inside Tabs');
    return ctx;
  };

  return {
    Tabs: ({ defaultValue, children, className }: { defaultValue: string; children: React.ReactNode; className?: string }) => {
      const [value, setValue] = React.useState(defaultValue);
      return <TabsContext.Provider value={{ value, setValue }}><div className={className}>{children}</div></TabsContext.Provider>;
    },
    TabsList: ({ children, 'aria-label': ariaLabel }: { children: React.ReactNode; 'aria-label'?: string }) => (
      <div role="tablist" aria-label={ariaLabel}>{children}</div>
    ),
    TabsTrigger: ({ value, children }: { value: string; children: React.ReactNode }) => {
      const ctx = useTabs();
      return <button type="button" role="tab" aria-selected={ctx.value === value} onClick={() => ctx.setValue(value)}>{children}</button>;
    },
    TabsContent: ({ value, children }: { value: string; children: React.ReactNode }) => {
      const ctx = useTabs();
      return ctx.value === value ? <div role="tabpanel">{children}</div> : null;
    },
  };
});

vi.mock('../shell/SecondaryRail', async () => {
  const tabs = await vi.importMock<typeof import('@loom/ui/tabs')>('@loom/ui/tabs');
  return {
    SecondaryRail: ({ items, 'aria-label': ariaLabel }: { items: Array<{ id: string; label: string }>; 'aria-label'?: string }) => (
      <tabs.TabsList aria-label={ariaLabel}>
        {items.map((item) => (
          <tabs.TabsTrigger key={item.id} value={item.id}>
            {item.label}
          </tabs.TabsTrigger>
        ))}
      </tabs.TabsList>
    ),
  };
});

vi.mock('@loom/ui/confirm-dialog', () => ({
  useConfirmDialog: () => [<div key="confirm-dialog" data-testid="confirm-dialog" />, confirmMock],
}));

vi.mock('@loom/ui/scroll-area', () => ({
  ScrollArea: ({ children }: { children: React.ReactNode }) => <div data-testid="scroll-area">{children}</div>,
}));

vi.mock('sonner', () => ({
  toast: toastMock,
}));

type Deferred<T> = {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (reason?: unknown) => void;
};

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

const runes = [
  {
    name: 'git-tools',
    version: '1.2.3',
    shortDescription: 'Git helper commands',
    enabled: true,
    author: 'Ada',
    source: { type: 'git', url: 'https://example.invalid/git-tools' },
    subcommands: ['sync', 'status'],
  },
  {
    name: 'docker-tools',
    version: '2.0.0',
    shortDescription: 'Docker helper commands',
    enabled: false,
  },
  {
    name: 'core-rune',
    version: '3.0.0',
    shortDescription: 'Always on',
    enabled: true,
    locked: true,
  },
];

const aspects = [
  {
    name: 'repo-detail',
    version: '1.0.0',
    shortDescription: 'Adds repo detail panes',
    enabled: true,
    type: 'detail-pane',
    author: 'Grace',
    tabs: [{ id: 'insights', label: 'Insights' }],
  },
  {
    name: 'status-widget',
    version: '1.1.0',
    shortDescription: 'Adds dashboard status',
    enabled: false,
    type: 'dashboard-widget',
    core: true,
  },
  {
    name: 'locked-theme',
    version: '2.0.0',
    shortDescription: 'Locked theme',
    enabled: true,
    type: 'theme',
    locked: true,
  },
  {
    name: 'unknown-kind',
    version: '2.1.0',
    shortDescription: 'Unknown type badge fallback',
    enabled: true,
    type: 'custom-kind',
  },
];

const cantrips: Record<string, Cantrip> = {
  build: {
    description: 'Build the selected repo',
    run: 'pnpm build',
    scope: 'single',
    group: 'Build',
    output: 'terminal',
    trigger: 'post-merge',
    ecosystem: 'node',
    core: true,
  },
  lint: {
    description: 'Lint changed files',
    run: 'pnpm lint',
    scope: 'all',
    group: 'Quality',
    trigger: 'manual',
    core: false,
  },
  docs: {
    description: '',
    run: 'pnpm docs',
    scope: 'single',
  },
};

function renderPanel(overrides: Partial<React.ComponentProps<typeof CodexPanel>> = {}) {
  const props = {
    onCantripsChanged: vi.fn(),
    onPluginsChanged: vi.fn(),
    ...overrides,
  };
  return { ...render(<CodexPanel {...props} />, { wrapper: MemoryRouter }), props };
}

/** Under a skin with no rail every section is already on the page. */
async function switchTo(label: string) {
  if (skinMock.id !== 'ledger') return;
  fireEvent.click(screen.getByRole('tab', { name: label }));
  await waitFor(() => expect(screen.getByRole('tab', { name: label })).toHaveAttribute('aria-selected', 'true'));
}

type Section = 'runes' | 'aspects' | 'cantrips';

/**
 * Seed one section, or all of them. A test of one section empties the others so
 * that its queries mean the same whether or not they share the page.
 */
function seedResolvedData(only?: Section) {
  const wanted = (section: Section) => only === undefined || only === section;
  apiMock.listRunes.mockResolvedValue({ runes: wanted('runes') ? runes : [] });
  apiMock.listAspects.mockResolvedValue({ aspects: wanted('aspects') ? aspects : [] });
  apiMock.getCantrips.mockResolvedValue(wanted('cantrips') ? cantrips : {});
}

// Every skin must offer the same content and actions, so the suite runs under each.
describe.each(['ledger', 'tarot'])('CodexView tabs under %s', (skin) => {
  beforeAll(() => {
    skinMock.id = skin;
  });

  afterEach(() => {
    cleanup();
  });

  beforeEach(() => {
    vi.resetAllMocks();
    confirmMock.mockResolvedValue(true);
    requestMock.mockResolvedValue({});
    seedResolvedData();
  });

  it('renders the runes loading state and fetched rune metadata', async () => {
    seedResolvedData('runes');
    const pending = deferred<{ runes: typeof runes }>();
    apiMock.listRunes.mockReturnValueOnce(pending.promise);
    renderPanel();

    expect(screen.queryByTestId('scroll-area')).not.toBeInTheDocument();
    pending.resolve({ runes });

    expect(await screen.findByText('git-tools')).toBeInTheDocument();
    expect(screen.getByText('Git helper commands')).toBeInTheDocument();
    expect(screen.getByText('by Ada')).toBeInTheDocument();
    expect(screen.getByText('git')).toBeInTheDocument();
    expect(screen.getByText('sync')).toBeInTheDocument();
    expect(screen.getByText('docker-tools')).toBeInTheDocument();
    expect(screen.getByTitle('Always enabled')).toBeInTheDocument();
  });

  it('enables, disables, and removes runes, then refetches and reports failures', async () => {
    seedResolvedData('runes');
    apiMock.listRunes
      .mockResolvedValueOnce({ runes })
      .mockResolvedValueOnce({ runes: [{ ...runes[0], enabled: false }] })
      .mockResolvedValueOnce({ runes })
      .mockResolvedValueOnce({ runes: runes.slice(1) });
    renderPanel();

    await screen.findByText('git-tools');
    fireEvent.click(screen.getByTitle('Disable'));
    await waitFor(() => expect(requestMock).toHaveBeenCalledWith('/runes/git-tools/disable', { method: 'POST' }));
    expect(toastMock.success).toHaveBeenCalledWith('git-tools disabled');

    fireEvent.click(await screen.findByTitle('Enable'));
    await waitFor(() => expect(requestMock).toHaveBeenCalledWith('/runes/git-tools/enable', { method: 'POST' }));
    expect(toastMock.success).toHaveBeenCalledWith('git-tools enabled');

    fireEvent.click(screen.getAllByTitle('Remove')[0]);
    await waitFor(() => expect(confirmMock).toHaveBeenCalledWith(expect.objectContaining({ title: 'Remove rune' })));
    await waitFor(() => expect(requestMock).toHaveBeenCalledWith('/runes/git-tools', { method: 'DELETE' }));
    expect(toastMock.success).toHaveBeenCalledWith('Removed git-tools');

    requestMock.mockRejectedValueOnce(new Error('enable failed'));
    fireEvent.click(await screen.findByTitle('Enable'));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to enable docker-tools'));
  });

  it('handles rune fetch errors, empty results, cancelled delete, and delete errors', async () => {
    seedResolvedData('runes');
    apiMock.listRunes.mockRejectedValueOnce(new Error('boom')).mockResolvedValueOnce({ runes: [] });
    const { unmount } = renderPanel();

    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to load runes'));
    expect(screen.getByText('No runes installed yet.')).toBeInTheDocument();
    unmount();

    cleanup();
    vi.resetAllMocks();
    confirmMock.mockResolvedValue(true);
    requestMock.mockResolvedValue({});
    seedResolvedData('runes');
    confirmMock.mockResolvedValueOnce(false).mockResolvedValueOnce(true);
    requestMock.mockRejectedValueOnce(new Error('delete failed'));
    renderPanel();
    await screen.findByText('git-tools');

    fireEvent.click(screen.getAllByTitle('Remove')[0]);
    await waitFor(() => expect(confirmMock).toHaveBeenCalledTimes(1));
    expect(requestMock).not.toHaveBeenCalled();

    fireEvent.click(screen.getAllByTitle('Remove')[0]);
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to remove git-tools'));
  });

  it('renders aspects and supports enable, disable, remove, and action errors', async () => {
    seedResolvedData('aspects');
    apiMock.listAspects
      .mockResolvedValueOnce({ aspects })
      .mockResolvedValueOnce({ aspects: [{ ...aspects[0], enabled: false }] })
      .mockResolvedValueOnce({ aspects })
      .mockResolvedValueOnce({ aspects: aspects.slice(1) });
    renderPanel();
    await switchTo('Aspects');

    expect(await screen.findByText('repo-detail')).toBeInTheDocument();
    expect(screen.getByText('detail-pane')).toBeInTheDocument();
    expect(screen.getByText('by Grace')).toBeInTheDocument();
    expect(screen.getByText('Insights')).toBeInTheDocument();
    expect(screen.getByText('status-widget')).toBeInTheDocument();
    expect(screen.getByText('core')).toBeInTheDocument();
    expect(screen.getByText('custom-kind')).toBeInTheDocument();

    fireEvent.click(screen.getAllByTitle('Disable')[0]);
    await waitFor(() => expect(requestMock).toHaveBeenCalledWith('/aspects/repo-detail/disable', { method: 'POST' }));
    expect(toastMock.success).toHaveBeenCalledWith('repo-detail disabled');

    fireEvent.click(await screen.findByTitle('Enable'));
    await waitFor(() => expect(requestMock).toHaveBeenCalledWith('/aspects/repo-detail/enable', { method: 'POST' }));
    expect(toastMock.success).toHaveBeenCalledWith('repo-detail enabled');

    fireEvent.click(screen.getAllByTitle('Remove')[0]);
    await waitFor(() => expect(requestMock).toHaveBeenCalledWith('/aspects/repo-detail', { method: 'DELETE' }));
    expect(toastMock.success).toHaveBeenCalledWith('Removed repo-detail');

    requestMock.mockRejectedValueOnce(new Error('enable failed'));
    fireEvent.click(screen.getByTitle('Enable'));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to enable status-widget'));
  }, 10000);

  it('handles aspect fetch errors, empty results, cancelled delete, and delete errors', async () => {
    seedResolvedData('aspects');
    apiMock.listAspects.mockRejectedValueOnce(new Error('boom')).mockResolvedValueOnce({ aspects: [] });
    renderPanel();
    await switchTo('Aspects');

    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to load aspects'));
    expect(screen.getByText('No aspects installed yet.')).toBeInTheDocument();

    cleanup();
    vi.resetAllMocks();
    confirmMock.mockResolvedValue(true);
    requestMock.mockResolvedValue({});
    seedResolvedData('aspects');
    confirmMock.mockResolvedValueOnce(false).mockResolvedValueOnce(true);
    requestMock.mockRejectedValueOnce(new Error('delete failed'));
    renderPanel();
    await switchTo('Aspects');
    await screen.findByText('repo-detail');

    fireEvent.click(screen.getAllByTitle('Remove')[0]);
    await waitFor(() => expect(confirmMock).toHaveBeenCalledTimes(1));
    expect(requestMock).not.toHaveBeenCalled();

    fireEvent.click(screen.getAllByTitle('Remove')[0]);
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to remove repo-detail'));
  });

  it('renders cantrips, searches, filters by core and user, and shows empty states', async () => {
    seedResolvedData('cantrips');
    renderPanel();
    await switchTo('Cantrips');

    expect(await screen.findByText('build')).toBeInTheDocument();
    expect(screen.getByText('Build the selected repo')).toBeInTheDocument();
    expect(screen.getByText('node')).toBeInTheDocument();
    expect(screen.getByText('post-merge')).toBeInTheDocument();
    expect(screen.getByText('terminal')).toBeInTheDocument();
    expect(screen.getByText('General')).toBeInTheDocument();

    fireEvent.change(screen.getByPlaceholderText('Search cantrips...'), { target: { value: 'quality' } });
    expect(screen.getByText('lint')).toBeInTheDocument();
    expect(screen.queryByText('build')).not.toBeInTheDocument();

    fireEvent.change(screen.getByPlaceholderText('Search cantrips...'), { target: { value: '' } });
    fireEvent.click(screen.getByRole('button', { name: 'Core (1)' }));
    expect(screen.getByText('build')).toBeInTheDocument();
    expect(screen.queryByText('lint')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'User (2)' }));
    expect(screen.getByText('lint')).toBeInTheDocument();
    expect(screen.queryByText('build')).not.toBeInTheDocument();

    fireEvent.change(screen.getByPlaceholderText('Search cantrips...'), { target: { value: 'missing' } });
    expect(screen.getByText('No cantrips match “missing”')).toBeInTheDocument();
  });

  it('adds, cancels, validates, deletes cantrips, and reports cantrip action failures', async () => {
    seedResolvedData('cantrips');
    const onCantripsChanged = vi.fn();
    apiMock.getCantrips
      .mockResolvedValueOnce(cantrips)
      .mockResolvedValueOnce({ ...cantrips, deploy: { description: 'Deploy', run: 'pnpm deploy', scope: 'all', group: 'Ops' } })
      .mockResolvedValueOnce(cantrips);
    renderPanel({ onCantripsChanged });
    await switchTo('Cantrips');
    await screen.findByText('build');

    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    fireEvent.change(screen.getByPlaceholderText('Name'), { target: { value: 'bad name' } });
    fireEvent.change(screen.getByPlaceholderText('Command (e.g., make lint)'), { target: { value: 'pnpm test' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(toastMock.error).toHaveBeenCalledWith('Cantrip name must not contain spaces');

    fireEvent.change(screen.getByPlaceholderText('Name'), { target: { value: 'deploy' } });
    fireEvent.change(screen.getByPlaceholderText('Group (optional)'), { target: { value: 'Ops' } });
    fireEvent.change(screen.getByPlaceholderText('Description'), { target: { value: 'Deploy app' } });
    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'all' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() => expect(requestMock).toHaveBeenCalledWith('/cantrips/add', {
      method: 'POST',
      body: JSON.stringify({ name: 'deploy', run: 'pnpm test', description: 'Deploy app', scope: 'all', group: 'Ops' }),
    }));
    expect(toastMock.success).toHaveBeenCalledWith('Added cantrip "deploy"');
    expect(onCantripsChanged).toHaveBeenCalledTimes(1);

    fireEvent.click((await screen.findAllByTitle('Remove'))[0]);
    await waitFor(() => expect(requestMock).toHaveBeenCalledWith('/cantrips/lint', { method: 'DELETE' }));
    expect(toastMock.success).toHaveBeenCalledWith('Removed "lint"');
    expect(onCantripsChanged).toHaveBeenCalledTimes(2);

    requestMock.mockRejectedValueOnce(new Error('add failed'));
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    fireEvent.change(screen.getByPlaceholderText('Name'), { target: { value: 'oops' } });
    fireEvent.change(screen.getByPlaceholderText('Command (e.g., make lint)'), { target: { value: 'false' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    fireEvent.change(screen.getByPlaceholderText('Name'), { target: { value: 'oops' } });
    fireEvent.change(screen.getByPlaceholderText('Command (e.g., make lint)'), { target: { value: 'false' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to add cantrip'));

    requestMock.mockRejectedValueOnce(new Error('delete failed'));
    fireEvent.click(screen.getAllByTitle('Remove')[0]);
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to remove "lint"'));
  }, 10000);

  it('handles cantrip loading, fetch errors, empty results, cancelled delete, and add-disabled state', async () => {
    seedResolvedData('cantrips');
    const pending = deferred<Record<string, Cantrip>>();
    apiMock.getCantrips.mockReturnValueOnce(pending.promise);
    const { unmount } = renderPanel();
    await switchTo('Cantrips');
    expect(screen.queryByPlaceholderText('Search cantrips...')).not.toBeInTheDocument();
    pending.resolve({});
    expect(await screen.findByText('No cantrips found.')).toBeInTheDocument();
    unmount();

    apiMock.getCantrips.mockRejectedValueOnce(new Error('boom'));
    renderPanel();
    await switchTo('Cantrips');
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to load cantrips'));
    expect(screen.getByText('No cantrips found.')).toBeInTheDocument();

    cleanup();
    vi.resetAllMocks();
    confirmMock.mockResolvedValue(true);
    requestMock.mockResolvedValue({});
    seedResolvedData('cantrips');
    confirmMock.mockResolvedValueOnce(false);
    renderPanel();
    await switchTo('Cantrips');
    await screen.findByText('lint');
    fireEvent.click(screen.getAllByTitle('Remove')[0]);
    await waitFor(() => expect(confirmMock).toHaveBeenCalledTimes(1));
    expect(requestMock).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    const save = screen.getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    fireEvent.change(screen.getByPlaceholderText('Name'), { target: { value: 'only-name' } });
    expect(save).toBeDisabled();
  });

  it('wires CodexView topbar and CodexPanel unmount callbacks', async () => {
    seedResolvedData('cantrips');
    const onCantripsChanged = vi.fn();
    const onPluginsChanged = vi.fn();
    apiMock.getCantrips.mockResolvedValueOnce(cantrips).mockResolvedValueOnce(cantrips);
    const { unmount, props } = renderPanel({ onCantripsChanged, onPluginsChanged });
    await switchTo('Cantrips');
    await screen.findByText('lint');

    fireEvent.click(screen.getAllByTitle('Remove')[0]);
    await waitFor(() => expect(props.onCantripsChanged).toHaveBeenCalledTimes(1));
    unmount();
    expect(onPluginsChanged).toHaveBeenCalledTimes(1);

    seedResolvedData('runes');
    render(<CodexView onCantripsChanged={onCantripsChanged} onPluginsChanged={onPluginsChanged} />, { wrapper: MemoryRouter });
    expect(await screen.findByText('git-tools')).toBeInTheDocument();
  });

  it('keeps the latest onPluginsChanged callback for panel unmount', () => {
    const first = vi.fn();
    const second = vi.fn();
    const { rerender, unmount } = render(<CodexPanel onCantripsChanged={vi.fn()} onPluginsChanged={first} />, { wrapper: MemoryRouter });
    rerender(<CodexPanel onCantripsChanged={vi.fn()} onPluginsChanged={second} />);

    unmount();
    expect(first).not.toHaveBeenCalled();
    expect(second).toHaveBeenCalledTimes(1);
  });

  it('keeps a bundled optional aspect toggleable but not removable, and refreshes plugin gating on toggle', async () => {
    seedResolvedData('aspects');
    const clusters = {
      name: 'clusters',
      version: '0.1.0',
      shortDescription: 'Kubernetes cluster health',
      enabled: false,
      type: 'dashboard-widget',
      core: false,
      locked: false,
      bundled: true,
    };
    apiMock.listAspects
      .mockResolvedValueOnce({ aspects: [clusters] })
      .mockResolvedValueOnce({ aspects: [{ ...clusters, enabled: true }] });
    const { props } = renderPanel();
    await switchTo('Aspects');

    expect(await screen.findByText('clusters')).toBeInTheDocument();
    expect(screen.queryByTitle('Remove')).not.toBeInTheDocument();
    expect(props.onPluginsChanged).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTitle('Enable'));

    await waitFor(() => expect(requestMock).toHaveBeenCalledWith('/aspects/clusters/enable', { method: 'POST' }));
    // The dock must gain the Clusters destination now, not when the Codex closes.
    await waitFor(() => expect(props.onPluginsChanged).toHaveBeenCalledTimes(1));
  });
});

describe('CodexView layout', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    seedResolvedData();
  });
  afterEach(cleanup);

  it('shows one section at a time behind a rail under ledger', async () => {
    skinMock.id = 'ledger';
    renderPanel();

    expect(await screen.findByText('git-tools')).toBeInTheDocument();
    expect(screen.getByRole('tablist', { name: 'Codex sections' })).toBeInTheDocument();
    expect(screen.queryByText('repo-detail')).not.toBeInTheDocument();
    expect(screen.queryByText('lint')).not.toBeInTheDocument();
  });

  it('shows every section on one page with no rail under tarot', async () => {
    skinMock.id = 'tarot';
    renderPanel();

    const plugins = within(await screen.findByRole('region', { name: 'Runes & Aspects' }));
    const listed = within(screen.getByRole('region', { name: 'Cantrips' }));
    expect(await plugins.findByText('git-tools')).toBeInTheDocument();
    expect(await plugins.findByText('repo-detail')).toBeInTheDocument();
    expect(await listed.findByText('lint')).toBeInTheDocument();
    expect(listed.getByText('Quality')).toBeInTheDocument();
    expect(screen.queryByRole('tablist')).not.toBeInTheDocument();
    expect(plugins.getAllByText('Rune')).toHaveLength(runes.length);
    expect(plugins.getAllByText('Aspect')).toHaveLength(aspects.length);
    for (const kind of [...plugins.getAllByText('Rune'), ...plugins.getAllByText('Aspect')]) {
      expect(kind).toHaveClass('uppercase', 'font-[family-name:var(--arc-ui-font)]');
      expect(kind).not.toHaveClass('italic');
    }
  });
});

describe('a Codex link to an aspect', () => {
  const familiarsAspect = { name: 'familiars', version: '1.0.0', shortDescription: 'Agent sessions', enabled: false, type: 'dashboard-widget' };

  afterEach(cleanup);

  it.each(['ledger', 'tarot'])('opens the Codex at its entry under %s', async (skin) => {
    skinMock.id = skin;
    vi.resetAllMocks();
    seedResolvedData('aspects');
    apiMock.listAspects.mockResolvedValue({ aspects: [familiarsAspect] });
    const scrolled = vi.fn();
    Element.prototype.scrollIntoView = scrolled;

    render(
      <MemoryRouter initialEntries={['/codex?aspect=familiars']}>
        <CodexPanel onCantripsChanged={vi.fn()} onPluginsChanged={vi.fn()} />
      </MemoryRouter>,
    );

    expect(await screen.findByText('familiars')).toBeInTheDocument();
    await waitFor(() => expect(scrolled).toHaveBeenCalledWith({ block: 'center' }));
    expect(scrolled.mock.contexts[0]).toHaveProperty('id', 'aspect-familiars');
  });
});
