/**
 * How a page asks for an agent session in the terminal of the Familiars page. The
 * request waits until that page is there to answer it, so it can be made from the
 * header on any other.
 */
import { useCallback, useEffect, useSyncExternalStore } from 'react';
import { useLocation, useNavigate } from 'react-router';
import type { Job } from '../../api/client';
import { FAMILIARS_PATH, familiarsLink } from '../familiar/familiarsLink';
import type { AgentDockControl } from '../instructions/agentSession';

/** Shows the session, goes on with an ended one, or lets go of one whose job is gone. */
export type DockAction = 'open' | 'resume' | 'forget';

interface DockRequest {
  action: DockAction;
  job: Job;
}

let waiting: DockRequest | null = null;
const listeners = new Set<() => void>();

function publish(next: DockRequest | null): void {
  waiting = next;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

const current = () => waiting;

/** Asks the Familiars page, which has to be open or about to be. */
export const askDock = (action: DockAction, job: Job) => publish({ action, job });

/** Asks for a session, going to the Familiars page first unless it is open. An open one keeps its tab. */
export function useShowSession(): (action: 'open' | 'resume', job: Job) => void {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  return useCallback(
    (action, job) => {
      askDock(action, job);
      if (pathname !== FAMILIARS_PATH) void navigate(familiarsLink({ tab: 'jobs', job: job.id }));
    },
    [navigate, pathname],
  );
}

function answer(agent: AgentDockControl, { action, job }: DockRequest): void {
  if (action === 'forget') {
    if (agent.session?.ended && agent.session.jobId === job.id) agent.end();
    return;
  }
  agent.open(job);
  if (action === 'resume') agent.resume();
}

/** Answers the requests, on the page that holds the terminal. */
export function useDockRequests(agent: AgentDockControl): void {
  const request = useSyncExternalStore(subscribe, current);
  useEffect(() => {
    // An effect can run twice for one request.
    if (!request || request !== waiting) return;
    publish(null);
    answer(agent, request);
  }, [request, agent]);
}
