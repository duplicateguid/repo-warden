/**
 * The agent's terminal, docked under the tabs of the Familiars page. Folded, it
 * keeps its size and its socket. A session in a job goes on without the page: a
 * lost socket is opened again, and only End session or the agent's exit ends it.
 */
import { lazy, Suspense, useMemo, useState } from 'react';
import { TOOLBAR_SECONDARY } from '../../lib/controls';
import { AGENT_SESSION_LABELS, agentSocketPath, canResume, isOpen, type AgentDockControl, type AgentSession } from './agentSession';
import { END_SESSION_LABEL } from './AgentSection';
import { repoName, TOOL_LABELS, type RepoNames } from './instructionRows';

const XTerminal = lazy(() => import('../XTerminal'));

export const TERMINAL_LABEL = 'Agent terminal';
export const HIDE_LABEL = 'Hide';
export const SHOW_LABEL = 'Show';
export const CLOSE_LABEL = 'Close';
export const RESUME_LABEL = 'Resume';
export const TAKE_BACK_LABEL = 'Show it here';
export const RECONNECTING_TEXT = 'reconnecting…';
export const ENDS_WITH_PAGE_NOTICE = 'Leaving or reloading this page ends the session.';

/** Out of sight and out of the tab order, but not resized or unmounted. */
const FOLDED = 'invisible h-0 overflow-hidden';
const DOCKED = 'mx-4 mb-3 shrink-0 overflow-hidden rounded-lg border border-[var(--arc-border)]';
const BODY_TEXT = 'px-3 py-2 text-xs text-[var(--arc-text-secondary)]';

/** A session that is a socket of this page, not a job. */
const endsWithPage = (session: AgentSession) => session.jobId === undefined && session.pending !== 'start';

function status(session: AgentSession, reconnecting: boolean): string {
  if (session.ended) return session.pending === 'resume' ? 'resuming…' : 'the session has ended';
  if (session.pending === 'start') return 'starting…';
  if (session.pending === 'end') return 'ending…';
  return reconnecting ? RECONNECTING_TEXT : '';
}

/** Only Claude's sessions are listed on the Sessions tab. */
function origin(session: AgentSession): string {
  const label = AGENT_SESSION_LABELS[session.kind];
  const parts = label ? [`started by “${label}”`] : [];
  if (endsWithPage(session) && session.tool === 'claude') parts.push('resume it from the Sessions tab');
  return parts.join(' · ');
}

function DockHeader({
  agent,
  session,
  repos,
  reconnecting,
}: Readonly<{ agent: AgentDockControl; session: AgentSession; repos: RepoNames; reconnecting: boolean }>) {
  const now = status(session, reconnecting);
  const waiting = session.pending === 'end' || session.pending === 'resume';
  return (
    <header className="arc-surface flex flex-wrap items-center gap-2 px-3 py-1.5 text-xs">
      <h2 className="font-semibold">
        {TOOL_LABELS[session.tool]} in {repoName(repos, session.repoId)}
      </h2>
      <p role="status" className="text-[var(--arc-text-primary)]">
        {now}
      </p>
      <p className="min-w-0 flex-1 text-[var(--arc-text-muted)]">{origin(session)}</p>
      {canResume(session) && (
        <button type="button" className={TOOLBAR_SECONDARY} disabled={waiting} onClick={agent.resume}>
          {RESUME_LABEL}
        </button>
      )}
      <button type="button" className={TOOLBAR_SECONDARY} onClick={agent.toggleHidden}>
        {session.hidden ? SHOW_LABEL : HIDE_LABEL}
      </button>
      <button type="button" className={TOOLBAR_SECONDARY} disabled={waiting} onClick={agent.end}>
        {session.ended ? CLOSE_LABEL : END_SESSION_LABEL}
      </button>
      {endsWithPage(session) && isOpen(session) && (
        <p className="basis-full text-[var(--arc-text-primary)]">{ENDS_WITH_PAGE_NOTICE}</p>
      )}
    </header>
  );
}

function Dock({ agent, session, repos }: Readonly<{ agent: AgentDockControl; session: AgentSession; repos: RepoNames }>) {
  const [reconnecting, setReconnecting] = useState(false);
  const [takenOver, setTakenOver] = useState('');
  const hosted = useMemo(() => ({ onReconnecting: setReconnecting, onTakenOver: setTakenOver }), []);
  return (
    <section aria-label={TERMINAL_LABEL} className={DOCKED}>
      <DockHeader agent={agent} session={session} repos={repos} reconnecting={reconnecting} />
      {takenOver && isOpen(session) && (
        <div role="alert" className="flex items-center gap-3 px-3 py-1.5 text-xs text-[var(--arc-text-primary)]">
          <span>{takenOver}</span>
          <button type="button" className={TOOLBAR_SECONDARY} onClick={agent.takeBack}>
            {TAKE_BACK_LABEL}
          </button>
        </div>
      )}
      <div className={session.hidden ? FOLDED : undefined}>
        <div className="h-[min(20rem,40vh)]">
          {session.pending === 'start' ? (
            <p className={BODY_TEXT}>Starting the agent…</p>
          ) : (
            <Suspense fallback={<p className={BODY_TEXT}>Loading terminal…</p>}>
              <XTerminal
                socketPath={agentSocketPath(session)}
                visible
                onEnd={() => agent.finished(session.key)}
                hosted={session.jobId === undefined ? undefined : hosted}
              />
            </Suspense>
          )}
        </div>
      </div>
    </section>
  );
}

export function AgentTerminal({ agent, repos = [] }: Readonly<{ agent: AgentDockControl; repos?: RepoNames }>) {
  const { session } = agent;
  if (!session) return null;
  return <Dock key={session.key} agent={agent} session={session} repos={repos} />;
}
