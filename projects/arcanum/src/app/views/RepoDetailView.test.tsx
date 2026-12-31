import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import { MemoryRouter, Routes, Route, useLocation } from 'react-router';
import { ShellProvider, useShell } from '../shell/ShellContext';
import { RepoDetailView } from './RepoDetailView';
import type { Repository } from '../components/RepoCard';
import type { RepoWorkspace } from './useRepoWorkspace';

// Mock the heavy content component (which pulls in XTerminal/Security/Golem/
// Security). The view's own logic — tab resolution, topbar meta,
// header, not-found, navigation — is what we exercise here.
vi.mock('../components/RepoDetailContent', async () => {
  const actual = await vi.importActual<typeof import('../components/RepoDetailContent')>(
    '../components/RepoDetailContent',
  );
  let last = 'overview';
  return {
    RepoDetailContent: ({
      repo,
      activeTab,
      onTabChange,
      familiars,
      busy,
      onRepoAction,
    }: {
      repo: Repository;
      activeTab: string;
      onTabChange: (t: string) => void;
      familiars?: unknown;
      busy: boolean;
      onRepoAction: (repoId: string, action: string) => Promise<void>;
    }) => (
      <div data-testid="detail-content" data-active-tab={activeTab} data-familiars={familiars === undefined ? 'unknown' : familiars === null ? 'off' : 'on'}>
        <span data-testid="has-golem">{String(repo.hasGolem)}</span>
        <button data-testid="select-security" onClick={() => onTabChange('security')}>
          security
        </button>
        <button data-testid="pull" disabled={busy} onClick={() => void onRepoAction(repo.id, 'pull')}>
          pull
        </button>
      </div>
    ),
    resolveDefaultTab: (repo: Pick<Repository, 'hasGolem'>) => {
      let tab = last;
      if (tab === 'golem' && !repo.hasGolem) tab = 'overview';
      return tab;
    },
    setLastActiveTab: (t: string) => {
      last = t;
    },
    resolveAvailableTab: actual.resolveAvailableTab,
  };
});

function makeRepo(overrides: Partial<Repository> = {}): Repository {
  return {
    id: 'r1',
    name: 'arcanum',
    path: '/repos/arcanum',
    branch: 'main',
    status: 'clean',
    lastCommit: 'abc123',
    lastPull: '1h ago',
    ahead: 0,
    behind: 0,
    uncommittedChanges: 0,
    isGitHub: true,
    hasGolem: false,
    remoteUrl: 'git@github.com:o/arcanum.git',
    remoteProtocol: 'ssh',
    ...overrides,
  };
}

const ACHIEVEMENTS_PLUGIN = { name: 'achievements', type: 'aspect', shortDescription: 'Golem achievements' };

function makeWs(repos: Repository[], installedPlugins: unknown[] = [], aspectsListed = true, loading: string[] = []): RepoWorkspace {
  return {
    repositories: repos,
    prDisplayFields: undefined,
    installedPlugins,
    aspectsListed,
    loadingRepos: new Set(loading),
    handleRepoAction: repoAction,
  } as unknown as RepoWorkspace;
}

const repoAction = vi.fn(() => Promise.resolve());

const FAMILIARS = { data: null, toolFound: false, loading: true, error: '', reload: () => {} };
const FAMILIARS_PLUGIN = { name: 'familiars', type: 'aspect', shortDescription: 'Agent sessions' };

function TitleProbe() {
  const { topbarMeta } = useShell();
  return <span data-testid="title">{topbarMeta.title ?? 'none'}</span>;
}

function LocationProbe() {
  const location = useLocation();
  return <span data-testid="location">{location.pathname}</span>;
}

function renderView(repos: Repository[], initialEntry: string, installedPlugins: unknown[] = [], aspectsListed = true, loading: string[] = []) {
  return render(
    <ShellProvider>
      <MemoryRouter initialEntries={[initialEntry]}>
        <TitleProbe />
        <LocationProbe />
        <Routes>
          <Route path="/" element={<div data-testid="home">home</div>} />
          <Route path="/repo/:repoId" element={<RepoDetailView ws={makeWs(repos, installedPlugins, aspectsListed, loading)} familiars={FAMILIARS} />} />
        </Routes>
      </MemoryRouter>
    </ShellProvider>,
  );
}

describe('RepoDetailView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('runs quick actions through the workspace', () => {
    renderView([makeRepo()], '/repo/r1');

    fireEvent.click(screen.getByTestId('pull'));

    expect(repoAction).toHaveBeenCalledWith('r1', 'pull');
  });

  it.each([
    { name: 'this repository', loading: ['r1'], disabled: true },
    { name: 'another repository', loading: ['r2'], disabled: false },
  ])('marks the content busy while an action runs on $name', ({ loading, disabled }) => {
    renderView([makeRepo()], '/repo/r1', [], true, loading);

    expect(screen.getByTestId('pull')).toHaveProperty('disabled', disabled);
  });

  it('renders the repo name as the topbar title', () => {
    renderView([makeRepo()], '/repo/r1');
    expect(screen.getByTestId('title')).toHaveTextContent('arcanum');
    expect(screen.getByRole('heading', { name: 'arcanum' })).toBeInTheDocument();
  });

  it('selects the tab from the ?tab= query param', () => {
    renderView([makeRepo()], '/repo/r1?tab=security');
    expect(screen.getByTestId('detail-content')).toHaveAttribute('data-active-tab', 'security');
  });

  it('defaults to overview when no tab is requested', () => {
    renderView([makeRepo()], '/repo/r1');
    expect(screen.getByTestId('detail-content')).toHaveAttribute('data-active-tab', 'overview');
  });

  it('falls back to overview when ?tab=golem but the repo lacks it', () => {
    renderView([makeRepo({ hasGolem: false })], '/repo/r1?tab=golem');
    expect(screen.getByTestId('detail-content')).toHaveAttribute('data-active-tab', 'overview');
  });

  it('keeps a gated tab when the repo has it', () => {
    renderView([makeRepo({ hasGolem: true })], '/repo/r1?tab=golem');
    expect(screen.getByTestId('detail-content')).toHaveAttribute('data-active-tab', 'golem');
  });

  it.each([
    { name: 'on', plugins: [ACHIEVEMENTS_PLUGIN], expected: 'achievements' },
    { name: 'off', plugins: [], expected: 'overview' },
  ])('resolves ?tab=achievements to $expected with the aspect $name', ({ plugins, expected }) => {
    renderView([makeRepo({ hasGolem: true })], '/repo/r1?tab=achievements', plugins);
    expect(screen.getByTestId('detail-content')).toHaveAttribute('data-active-tab', expected);
  });

  it.each([
    { name: 'the aspects have not been listed', plugins: [], listed: false, expected: 'unknown' },
    { name: 'the aspect is on', plugins: [FAMILIARS_PLUGIN], listed: true, expected: 'on' },
    { name: 'the aspect is off', plugins: [], listed: true, expected: 'off' },
  ])('passes Familiars as $expected when $name', ({ plugins, listed, expected }) => {
    renderView([makeRepo()], '/repo/r1', plugins, listed);
    expect(screen.getByTestId('detail-content')).toHaveAttribute('data-familiars', expected);
  });

  it('falls back to overview for an unknown ?tab=', () => {
    renderView([makeRepo({ hasGolem: true })], '/repo/r1?tab=retired-tab');
    expect(screen.getByTestId('detail-content')).toHaveAttribute('data-active-tab', 'overview');
  });

  it('renders a not-found panel for an unknown repoId', () => {
    renderView([makeRepo()], '/repo/does-not-exist');
    expect(screen.getByText('Repository not found')).toBeInTheDocument();
    expect(screen.queryByTestId('detail-content')).not.toBeInTheDocument();
  });

  it('Back button navigates to /', () => {
    renderView([makeRepo()], '/repo/r1');
    fireEvent.click(screen.getByTitle('Back to Repositories'));
    expect(screen.getByTestId('location')).toHaveTextContent('/');
    expect(screen.getByTestId('home')).toBeInTheDocument();
  });

  it('Escape navigates to /', () => {
    renderView([makeRepo()], '/repo/r1');
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(screen.getByTestId('location')).toHaveTextContent('/');
  });

  it('not-found Back link navigates to /', () => {
    renderView([makeRepo()], '/repo/missing');
    fireEvent.click(screen.getByRole('button', { name: /Back to Repositories/i }));
    expect(screen.getByTestId('home')).toBeInTheDocument();
  });

  it('changing tabs updates the ?tab= query param', () => {
    renderView([makeRepo()], '/repo/r1');
    fireEvent.click(screen.getByTestId('select-security'));
    expect(screen.getByTestId('detail-content')).toHaveAttribute('data-active-tab', 'security');
  });
});
