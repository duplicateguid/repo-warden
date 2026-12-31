import type { ComponentType } from 'react';
import {
  LayoutGrid,
  GitPullRequest,
  Cat,
  Globe,
  BookOpen,
  BarChart3,
  Award,
} from 'lucide-react';
import type { InstalledPlugin } from '../api/client';
import { ACHIEVEMENTS_PATH } from '../lib/achievements';

/**
 * Context passed to a destination's `isAvailable` predicate so the dock can hide
 * destinations whose backing plugin/aspect is not installed.
 */
export interface DestinationContext {
  /** Whether a tracked repository is built with golem; absent while unknown. */
  golemInUse?: boolean;
  installedPlugins: InstalledPlugin[];
  /** Whether Claude Code or Copilot is set up on this machine; absent while unknown. */
  familiarsAvailable?: boolean;
}

export interface Destination {
  /** Stable identifier, also used as a test/QA hook. */
  id: string;
  /** Route path (relative to the shell layout route). The Repositories root uses ''. */
  path: string;
  /** Human-readable label shown in the topbar title and rail tooltip. */
  label: string;
  /** Rail icon. */
  icon: ComponentType<{ className?: string }>;
  /** When true, the route should match exactly (used for the index route). */
  end?: boolean;
  /**
   * Optional availability gate, used to hide a destination whose backing
   * plugin/aspect is not installed. When omitted the destination is always
   * available. Returning false removes the destination from the dock entirely
   * and skips its route.
   */
  isAvailable?: (ctx: DestinationContext) => boolean;
  /**
   * False when the destination is switched off: neither its tile nor its route
   * exists, whatever `routedWhenHidden` says.
   */
  isEnabled?: (ctx: DestinationContext) => boolean;
  /**
   * The route exists even while the dock hides the tile, so a link to it still
   * resolves to this destination.
   */
  routedWhenHidden?: boolean;
}

/** Name of the optional Kubernetes clusters aspect. */
export const CLUSTERS_ASPECT = 'clusters';

/** Name of the aspect behind every achievements surface. */
export const ACHIEVEMENTS_ASPECT = 'achievements';
/** Name of the Familiars aspect, which ships enabled and can be disabled. */
export const FAMILIARS_ASPECT = 'familiars';

/**
 * Whether the named aspect is installed and enabled. `installedPlugins` only
 * ever lists enabled plugins, so presence is the whole test.
 */
export function isAspectEnabled(plugins: InstalledPlugin[], name: string): boolean {
  return plugins.some((p) => p.type === 'aspect' && p.name === name);
}

/** Whether a destination's backing plugin/aspect is available for the given context. */
function isAvailable(dest: Destination, ctx: DestinationContext): boolean {
  return dest.isAvailable ? dest.isAvailable(ctx) : true;
}

const achievementsEnabled = (ctx: DestinationContext) => isAspectEnabled(ctx.installedPlugins, ACHIEVEMENTS_ASPECT);

function isFamiliarsEnabled(ctx: DestinationContext): boolean {
  return isAspectEnabled(ctx.installedPlugins, FAMILIARS_ASPECT);
}

/** The ordered list of top-level destinations rendered in the floating dock. */
export const DESTINATIONS: Destination[] = [
  { id: 'repositories', path: '', label: 'Repositories', icon: LayoutGrid, end: true },
  { id: 'pull-requests', path: 'pull-requests', label: 'Pull Requests', icon: GitPullRequest },
  {
    id: 'familiars',
    path: 'familiars',
    label: 'Familiars',
    icon: Cat,
    // Hidden on a machine with neither Claude Code nor Copilot.
    isAvailable: (ctx) => isFamiliarsEnabled(ctx) && ctx.familiarsAvailable === true,
    isEnabled: isFamiliarsEnabled,
    routedWhenHidden: true,
  },
  {
    id: 'clusters',
    path: 'clusters',
    label: 'Clusters',
    icon: Globe,
    // Optional aspect: hidden until enabled in the Codex.
    isAvailable: (ctx) => isAspectEnabled(ctx.installedPlugins, CLUSTERS_ASPECT),
  },
  { id: 'codex', path: 'codex', label: 'Codex', icon: BookOpen },
  { id: 'stats', path: 'stats', label: 'Stats', icon: BarChart3 },
  {
    id: 'achievements',
    path: ACHIEVEMENTS_PATH,
    label: 'Achievements',
    icon: Award,
    // Only golem has achievements; a link to them resolves while the aspect is on.
    isAvailable: (ctx) => achievementsEnabled(ctx) && ctx.golemInUse === true,
    isEnabled: achievementsEnabled,
    routedWhenHidden: true,
  },
];

/**
 * Returns the destinations available in the given context, excluding those
 * whose backing plugin/aspect is unavailable.
 */
export function dockDestinations(ctx: DestinationContext): Destination[] {
  return DESTINATIONS.filter((d) => isAvailable(d, ctx));
}

/** Normalizes a router pathname to a leading-slash-free, trailing-slash-free path. */
function normalizePath(pathname: string): string {
  let start = 0;
  let end = pathname.length;
  while (start < end && pathname[start] === '/') start++;
  while (end > start && pathname[end - 1] === '/') end--;
  return pathname.slice(start, end);
}

/**
 * Resolves the active destination from a pathname. The longest matching path
 * wins so that nested routes (e.g. `/clusters/health`) still resolve to their
 * parent destination. Falls back to the Repositories root when nothing matches.
 */
export function resolveActiveDestination(
  pathname: string,
  ctx: DestinationContext,
): Destination {
  const normalized = normalizePath(pathname);
  const candidates = DESTINATIONS.filter(
    (d) => (d.isEnabled?.(ctx) ?? true) && (d.routedWhenHidden || isAvailable(d, ctx)),
  );
  const root = candidates.find((d) => d.path === '') ?? DESTINATIONS[0];

  if (normalized === '') return root;

  let best: Destination | undefined;
  for (const dest of candidates) {
    if (dest.path === '') continue;
    if (normalized === dest.path || normalized.startsWith(`${dest.path}/`)) {
      if (!best || dest.path.length > best.path.length) best = dest;
    }
  }

  return best ?? root;
}
