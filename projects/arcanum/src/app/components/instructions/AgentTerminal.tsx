/**
 * The agent's terminal, docked under the tables and the pane. Folded or behind
 * another tab it keeps its size and its socket: only End session, leaving the
 * page or a reload ends the session.
 */
import { lazy, Suspense } from 'react';
import { TOOLBAR_SECONDARY } from '../../lib/controls';
import { AGENT_SESSION_LABELS, agentSocketPath, type AgentSession, type AgentSessionControl } from './agentSession';
import { END_SESSION_LABEL } from './AgentSection';
import { repoName, TOOL_LABELS, type RepoNames } from './instructionRows';

const XTerminal = lazy(() => import('../XTerminal'));

export const TERMINAL_LABEL = 'Agent terminal';
export const HIDE_LABEL = 'Hide';
export const SHOW_LABEL = 'Show';
export const CLOSE_LABEL = 'Close terminal';

/** Out of sight and out of the tab order, but not resized or unmounted. */
const FOLDED = 'invisible h-0 overflow-hidden';
const DOCKED = 'mx-4 mb-3 shrink-0 overflow-hidden rounded-lg border border-[var(--arc-border)]';

/** Only Claude's sessions are listed on the Sessions tab. */
function note({ kind, tool, ended }: AgentSession): string {
  const parts = [`started by “${AGENT_SESSION_LABELS[kind]}”`];
  parts.push(ended ? 'the session has ended' : 'ends when you close it, leave this page or reload it');
  if (tool === 'claude') parts.push('resume it from the Sessions tab');
  return parts.join(' · ');
}

export function AgentTerminal({
  agent,
  repos = [],
  away,
}: Readonly<{
  agent: AgentSessionControl;
  repos?: RepoNames;
  /** Another tab is shown. */
  away: boolean;
}>) {
  const { session } = agent;
  if (!session) return null;
  return (
    <section aria-label={TERMINAL_LABEL} className={away ? FOLDED : DOCKED}>
      <header className="arc-surface flex flex-wrap items-center gap-2 px-3 py-1.5 text-xs">
        <h2 className="font-semibold">
          {TOOL_LABELS[session.tool]} in {repoName(repos, session.repoId)}
        </h2>
        <p className="min-w-0 flex-1 text-[var(--arc-text-muted)]">{note(session)}</p>
        <button type="button" className={TOOLBAR_SECONDARY} onClick={agent.toggleHidden}>
          {session.hidden ? SHOW_LABEL : HIDE_LABEL}
        </button>
        <button
          type="button"
          aria-label={session.ended ? CLOSE_LABEL : END_SESSION_LABEL}
          title={session.ended ? CLOSE_LABEL : END_SESSION_LABEL}
          className={TOOLBAR_SECONDARY}
          onClick={agent.end}
        >
          ✕
        </button>
      </header>
      <div className={session.hidden ? FOLDED : undefined}>
        <div className="h-[min(20rem,40vh)]">
          <Suspense fallback={<p className="px-3 py-2 text-xs text-[var(--arc-text-secondary)]">Loading terminal…</p>}>
            <XTerminal key={session.key} socketPath={agentSocketPath(session)} visible onEnd={() => agent.finished(session.key)} />
          </Suspense>
        </div>
      </div>
    </section>
  );
}
