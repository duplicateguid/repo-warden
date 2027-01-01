/**
 * The one agent terminal of the Instructions tab: which repository it is in,
 * what it was started for, and how it ends. A request names the repository and
 * the kind only: the server chooses the program and what it is told first.
 */
import { useCallback, useRef, useState } from 'react';
import type { InstructionAgentSessionKind, InstructionTool } from '../../api/client';

export const AGENT_SESSION_LABELS: Record<InstructionAgentSessionKind, string> = {
  draft: 'Draft instructions',
  shared_source: 'Give one shared source',
  work: 'Work on these with an agent',
};

export interface AgentSession {
  /** Tells one session from the next. */
  key: number;
  repoId: string;
  kind: InstructionAgentSessionKind;
  tool: InstructionTool;
  /** The terminal is folded to its header; the session runs on. */
  hidden: boolean;
  /** It is over, and the terminal only shows what it said. */
  ended: boolean;
}

export interface AgentSessionControl {
  session: AgentSession | null;
  /** Opens a terminal, unless one is already open. */
  start: (repoId: string, kind: InstructionAgentSessionKind, tool: InstructionTool) => void;
  /** Takes the terminal away, which ends a session that is still open. */
  end: () => void;
  /** Said by the terminal of the session with the key, when it is over by itself. */
  finished: (key: number) => void;
  toggleHidden: () => void;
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

export const agentSocketPath = ({ repoId, kind }: Pick<AgentSession, 'repoId' | 'kind'>) =>
  `/ws/terminal/agent?repoId=${encodeURIComponent(repoId)}&kind=${kind}`;

/** `onOver` is called once for each session, when it ends. */
export function useAgentSession(onOver: () => unknown): AgentSessionControl {
  const [session, setSession] = useState<AgentSession | null>(null);
  // Read by the callbacks, which may run before the next render.
  const current = useRef(session);
  const count = useRef(0);

  const publish = useCallback((next: AgentSession | null) => {
    current.current = next;
    setSession(next);
  }, []);

  const start = useCallback<AgentSessionControl['start']>(
    (repoId, kind, tool) => {
      if (isOpen(current.current)) return;
      count.current += 1;
      publish({ key: count.current, repoId, kind, tool, hidden: false, ended: false });
    },
    [publish],
  );

  const end = useCallback(() => {
    const open = isOpen(current.current);
    publish(null);
    if (open) onOver();
  }, [publish, onOver]);

  const finished = useCallback(
    (key: number) => {
      const held = current.current;
      if (!isOpen(held) || held.key !== key) return;
      publish({ ...held, ended: true });
      onOver();
    },
    [publish, onOver],
  );

  const toggleHidden = useCallback(() => {
    const held = current.current;
    if (held) publish({ ...held, hidden: !held.hidden });
  }, [publish]);

  return { session, start, end, finished, toggleHidden };
}
