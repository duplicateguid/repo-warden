/**
 * The one agent terminal of the Familiars page: which repository it is in, what
 * it was started for, and how it ends. A request names the repository and the
 * kind only: the server chooses the program and what it is told first.
 *
 * A session runs in a job, which outlives the page, so the page also finds the
 * ones that run already. Where jobs cannot be run, the session is its socket, and
 * ends with the page.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';
import {
  api,
  ApiError,
  JOBS_UNAVAILABLE_CODE,
  type AgentSessionResponse,
  type InstructionAgentSessionKind,
  type InstructionTool,
  type Job,
} from '../../api/client';
import { errorMessage } from '../../lib/errorMessage';
import { isUnfinished } from '../jobs/jobModel';
import { refreshJobs, type JobsSnapshot } from '../jobs/jobStore';

export const AGENT_SESSION_LABELS: Record<InstructionAgentSessionKind, string> = {
  draft: 'Draft instructions',
  shared_source: 'Give one shared source',
  work: 'Work on these with an agent',
};

export interface AgentSession {
  /** Tells one session from the next, and one attachment to a session from the next. */
  key: number;
  repoId: string;
  kind: InstructionAgentSessionKind;
  tool: InstructionTool;
  /** The terminal is folded to its header; the session runs on. */
  hidden: boolean;
  /** It is over, and the terminal only shows what it said. */
  ended: boolean;
  /** The job it runs in; absent for one that ends with the page, and while it starts. */
  jobId?: string;
  /** What the server has been asked for and has not answered yet. */
  pending?: 'start' | 'end' | 'resume';
}

export interface AgentSessionControl {
  session: AgentSession | null;
  /** Starts a session and opens its terminal, unless one is already open. */
  start: (repoId: string, kind: InstructionAgentSessionKind, tool: InstructionTool) => void;
  /**
   * Ends an open session. The terminal of one in a job stays, to be read, resumed
   * or closed. For a session that is over, it takes the terminal away.
   */
  end: () => void;
  /** Said by the terminal of the session with the key, when it is over by itself. */
  finished: (key: number) => void;
  toggleHidden: () => void;
}

/** What the page that holds the terminal can do besides. */
export interface AgentDockControl extends AgentSessionControl {
  /** Shows the session of a job, running or ended, in place of the one shown. */
  open: (job: Job) => void;
  /** Attaches again to a session that another window has taken over. */
  takeBack: () => void;
  /** Goes on with the shown session, which has ended. */
  resume: () => void;
}

const nothing = () => {};

/** No terminal, and none to be had. */
export const NO_AGENT: AgentSessionControl = {
  session: null,
  start: nothing,
  end: nothing,
  finished: nothing,
  toggleHidden: nothing,
};

export const isOpen = (session: AgentSession | null): session is AgentSession => session !== null && !session.ended;

/** Only Claude takes the id of a session to go on with. */
export const canResume = ({ ended, jobId, tool }: AgentSession) => ended && jobId !== undefined && tool === 'claude';

const SOCKET_PATH = '/ws/terminal/agent';

/** Attaches to the job of a session, or starts a session that is its socket. */
export const agentSocketPath = ({ repoId, kind, jobId }: Pick<AgentSession, 'repoId' | 'kind' | 'jobId'>) =>
  jobId === undefined
    ? `${SOCKET_PATH}?repoId=${encodeURIComponent(repoId)}&kind=${kind}`
    : `${SOCKET_PATH}?job=${encodeURIComponent(jobId)}`;

const reportFailure = (err: unknown) => void toast.error(errorMessage(err));

/** The job of a new session, or undefined where jobs cannot be run. */
async function startInJob(repoId: string, kind: InstructionAgentSessionKind): Promise<string | undefined> {
  try {
    return (await api.startAgentSession(repoId, kind)).jobId;
  } catch (err) {
    if (err instanceof ApiError && err.code === JOBS_UNAVAILABLE_CODE) return undefined;
    throw err;
  }
}

/** What the terminal shows of a job, if that is a session. The server has checked its kind. */
function sessionOf(job: Job): Omit<AgentSession, 'key'> | null {
  if (!job.session) return null;
  return {
    repoId: job.repoId ?? '',
    kind: job.session.kind as InstructionAgentSessionKind,
    tool: job.session.tool,
    hidden: false,
    ended: !isUnfinished(job),
    jobId: job.id,
  };
}

/** The session that the terminal shows, and the same for callbacks that run before the next render. */
function useHeldSession() {
  const [session, setSession] = useState<AgentSession | null>(null);
  const current = useRef(session);
  const count = useRef(0);

  const publish = useCallback((next: AgentSession | null) => {
    current.current = next;
    setSession(next);
  }, []);

  /** Shows a session under a new key, which it returns. */
  const show = useCallback(
    (next: Omit<AgentSession, 'key'>) => {
      count.current += 1;
      publish({ ...next, key: count.current });
      return count.current;
    },
    [publish],
  );

  /** Changes the session with the key, if it is still the one shown; says whether it is. */
  const change = useCallback(
    (key: number, fields: Partial<AgentSession>) => {
      const held = current.current;
      if (held?.key !== key) return false;
      publish({ ...held, ...fields });
      return true;
    },
    [publish],
  );

  return { session, current, publish, show, change };
}

/**
 * Shows the newest running session, once, when the jobs are first known. Later it
 * would take a session away from the window it was started in.
 */
function useRunningSession({ jobs, loaded, error }: JobsSnapshot, isFree: () => boolean, open: (job: Job) => void) {
  const looked = useRef(false);
  useEffect(() => {
    if (looked.current || !loaded || error) return;
    looked.current = true;
    const newest = jobs.find((job) => job.kind === 'session' && isUnfinished(job));
    if (newest && isFree()) open(newest);
  }, [jobs, loaded, error, isFree, open]);
}

/** `onOver` is called once for each session, when it ends. */
export function useAgentSession(onOver: () => unknown, jobs: JobsSnapshot): AgentDockControl {
  const { session, current, publish, show, change } = useHeldSession();

  const finished = useCallback(
    (key: number) => {
      const held = current.current;
      if (!isOpen(held) || held.key !== key) return;
      publish({ ...held, ended: true, pending: undefined });
      if (held.jobId !== undefined) void refreshJobs();
      onOver();
    },
    [current, publish, onOver],
  );

  const start = useCallback<AgentSessionControl['start']>(
    (repoId, kind, tool) => {
      const held = current.current;
      if (held && (!held.ended || held.pending)) return;
      const key = show({ repoId, kind, tool, hidden: false, ended: false, pending: 'start' });
      startInJob(repoId, kind)
        .then((jobId) => {
          const shown = change(key, { jobId, pending: undefined });
          if (jobId === undefined) return undefined;
          void refreshJobs();
          // Ended before there was a job to end.
          return shown ? undefined : api.cancelJob(jobId);
        })
        .catch((err: unknown) => {
          if (current.current?.key === key) publish(null);
          reportFailure(err);
        });
    },
    [current, publish, show, change],
  );

  const endJob = useCallback(
    (key: number, jobId: string) => {
      change(key, { pending: 'end' });
      api
        .cancelJob(jobId)
        .then(() => finished(key))
        .catch((err: unknown) => {
          // It may have ended by itself, which its terminal or the list of jobs says.
          void refreshJobs();
          if (current.current?.key !== key || current.current.ended) return;
          change(key, { pending: undefined });
          reportFailure(err);
        });
    },
    [current, change, finished],
  );

  const end = useCallback(() => {
    const held = current.current;
    if (!held || held.pending === 'end' || held.pending === 'resume') return;
    if (isOpen(held) && held.jobId !== undefined) {
      endJob(held.key, held.jobId);
      return;
    }
    publish(null);
    if (isOpen(held) && !held.pending) onOver();
  }, [current, publish, endJob, onOver]);

  const open = useCallback(
    (job: Job) => {
      const next = sessionOf(job);
      const held = current.current;
      if (!next || held?.pending) return;
      // What an ended session printed is in its terminal only.
      if (held?.ended && held.jobId === job.id) change(held.key, { hidden: false });
      else show(next);
    },
    [current, show, change],
  );

  const takeBack = useCallback(() => {
    const held = current.current;
    if (isOpen(held) && held.jobId !== undefined && !held.pending) show({ ...held, hidden: false });
  }, [current, show]);

  const resume = useCallback(() => {
    const held = current.current;
    if (!held || !canResume(held) || held.pending || held.jobId === undefined) return;
    change(held.key, { pending: 'resume' });
    api
      .resumeAgentSession(held.jobId)
      .then(({ jobId }: AgentSessionResponse) => {
        void refreshJobs();
        show({ ...held, jobId, hidden: false, ended: false, pending: undefined });
      })
      .catch((err: unknown) => {
        change(held.key, { pending: undefined });
        reportFailure(err);
      });
  }, [current, show, change]);

  const toggleHidden = useCallback(() => {
    const held = current.current;
    if (held) publish({ ...held, hidden: !held.hidden });
  }, [current, publish]);

  const isFree = useCallback(() => current.current === null, [current]);
  useRunningSession(jobs, isFree, open);

  // A session that another window shows ends without a word to this one.
  useEffect(() => {
    const held = current.current;
    const job = jobs.jobs.find(({ id }) => id === held?.jobId);
    if (held && job && !isUnfinished(job)) finished(held.key);
  }, [jobs.jobs, current, finished]);

  return { session, start, end, finished, toggleHidden, open, takeBack, resume };
}
