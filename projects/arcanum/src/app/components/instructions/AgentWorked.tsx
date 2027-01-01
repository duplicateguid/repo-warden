/**
 * Says of a finding that an agent session ended in its repository, and links to
 * that session's job. The agent may have left its work on a branch, so that the
 * finding is back in the checkout.
 */
import { Link } from 'react-router';
import { formatRelativeTime } from '../../lib/relativeTime';
import { familiarsLink } from '../familiar/familiarsLink';
import type { PaneActions } from './PassActions';

export const AGENT_WORKED_TEXT = 'An agent worked on this';

export function AgentWorked({ repoId, actions }: Readonly<{
  repoId: string;
  actions: Pick<PaneActions, 'agentRepoIds' | 'endedSessions'>;
}>) {
  const job = actions.endedSessions.get(repoId);
  // While another works there, the controls say that.
  if (!job || actions.agentRepoIds.includes(repoId)) return null;
  return (
    <p className="mt-0.5">
      <Link to={familiarsLink({ tab: 'jobs', job: job.id })} className="text-[var(--arc-accent-cyan)] underline underline-offset-2">
        {AGENT_WORKED_TEXT} {formatRelativeTime(job.finishedAt ?? job.createdAt)}
      </Link>
    </p>
  );
}
