// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  DESTINATIONS,
  dockDestinations,
  isAspectEnabled,
  resolveActiveDestination,
  type DestinationContext,
} from './destinations';
import type { InstalledPlugin } from '../api/client';

function ctx(plugins: InstalledPlugin[] = []): DestinationContext {
  return { installedPlugins: plugins };
}

/** The optional clusters aspect, as it appears once enabled in the Codex. */
const clustersAspect: InstalledPlugin = { name: 'clusters', type: 'aspect', shortDescription: 'Kubernetes clusters' };

const achievementsAspect: InstalledPlugin = { name: 'achievements', type: 'aspect', shortDescription: 'Golem achievements' };
const familiarsAspect: InstalledPlugin = { name: 'familiars', type: 'aspect', shortDescription: 'Agent sessions' };

const defaultDestinationIds = ['repositories', 'pull-requests', 'codex', 'stats'];
const destinationIds = ['repositories', 'pull-requests', 'clusters', 'codex', 'stats'];
const familiarIds = ['repositories', 'pull-requests', 'familiars', 'codex', 'stats'];

describe('DESTINATIONS registry', () => {
  it('starts with Repositories at the index route', () => {
    expect(DESTINATIONS[0]).toMatchObject({ id: 'repositories', path: '', end: true });
  });

  it.each([
    { id: 'pull-requests', path: 'pull-requests' },
    { id: 'clusters', path: 'clusters' },
    { id: 'codex', path: 'codex' },
  ])('registers $id as a routable top-level destination', ({ id, path }) => {
    const destination = DESTINATIONS.find(d => d.id === id);
    expect(destination).toMatchObject({ id, path });
  });
});

describe('dockDestinations', () => {
  it('hides the optional Clusters destination by default', () => {
    expect(dockDestinations(ctx()).map(d => d.id)).toEqual(defaultDestinationIds);
  });

  it('shows Familiars third once the session registry is known to exist', () => {
    const enabled = ctx([familiarsAspect]);
    expect(dockDestinations({ ...enabled, familiarsAvailable: true }).map(d => d.id)).toEqual(familiarIds);
    expect(dockDestinations({ ...enabled, familiarsAvailable: false }).map(d => d.id)).toEqual(defaultDestinationIds);
  });

  it('hides Familiars while its aspect is disabled, registry or not', () => {
    expect(dockDestinations({ ...ctx(), familiarsAvailable: true }).map(d => d.id)).toEqual(defaultDestinationIds);
    expect(resolveActiveDestination('/familiars', { ...ctx(), familiarsAvailable: true }).id).toBe('repositories');
  });

  it('surfaces Clusters once its aspect is enabled', () => {
    expect(dockDestinations(ctx([clustersAspect])).map(d => d.id)).toEqual(destinationIds);
  });
});

describe('the Achievements destination', () => {
  it.each([
    { name: 'shows once a tracked repository is built with golem', golemInUse: true, shown: true },
    { name: 'stays out of the dock when none is', golemInUse: false, shown: false },
    { name: 'stays out of the dock while that is unknown', golemInUse: undefined, shown: false },
  ])('$name', ({ golemInUse, shown }) => {
    const ids = dockDestinations({ ...ctx([achievementsAspect]), golemInUse }).map(d => d.id);
    expect(ids.includes('achievements')).toBe(shown);
  });

  it('comes last and is found by its path', () => {
    expect(dockDestinations({ ...ctx([achievementsAspect]), golemInUse: true }).at(-1)).toMatchObject({ id: 'achievements', path: 'achievements' });
    // With the aspect on the route is there, so a link resolves even while the dock hides the tile.
    expect(resolveActiveDestination('/achievements', ctx([achievementsAspect])).id).toBe('achievements');
  });

  it('is gone from the dock and the routes while its aspect is off', () => {
    const off = { ...ctx(), golemInUse: true };
    expect(dockDestinations(off).map(d => d.id)).not.toContain('achievements');
    expect(resolveActiveDestination('/achievements', off).id).toBe('repositories');
  });
});

describe('isAspectEnabled', () => {
  it('matches enabled aspects by name and ignores runes of the same name', () => {
    expect(isAspectEnabled([clustersAspect], 'clusters')).toBe(true);
    expect(isAspectEnabled([], 'clusters')).toBe(false);
    expect(isAspectEnabled([{ ...clustersAspect, type: 'rune' }], 'clusters')).toBe(false);
  });
});

describe('resolveActiveDestination', () => {
  it.each([
    { pathname: '/', expectedId: 'repositories' },
    { pathname: '', expectedId: 'repositories' },
    { pathname: '/pull-requests', expectedId: 'pull-requests' },
    // Routed even while the dock tile is hidden.
    { pathname: '/familiars', expectedId: 'familiars' },
    { pathname: '/clusters', expectedId: 'clusters' },
    { pathname: '/clusters/health', expectedId: 'clusters' },
    { pathname: '/codex', expectedId: 'codex' },
    { pathname: '/repo/abc', expectedId: 'repositories' },
    { pathname: '/unknown-route', expectedId: 'repositories' },
  ])('resolves $pathname to $expectedId', ({ pathname, expectedId }) => {
    expect(resolveActiveDestination(pathname, ctx([clustersAspect, familiarsAspect])).id).toBe(expectedId);
  });

  it('falls back to Repositories for /clusters while the aspect is disabled', () => {
    expect(resolveActiveDestination('/clusters', ctx()).id).toBe('repositories');
  });

  it('fully strips many leading and trailing slashes before resolving', () => {
    const manySlashes = '/'.repeat(5000);
    expect(resolveActiveDestination(`${manySlashes}clusters${manySlashes}`, ctx([clustersAspect])).id).toBe('clusters');
  });
});
