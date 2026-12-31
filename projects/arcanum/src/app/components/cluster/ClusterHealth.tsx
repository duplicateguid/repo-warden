import { useState, useCallback, useRef } from 'react';
import type { ProblemPod, ClusterDataCache } from './types';
import { Skeleton } from '@loom/ui/skeleton';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { Loader2 } from 'lucide-react';
import {
  KubectlMissingBanner,
  ProblemPodCard,
  NodeResourceBar,
  WarningEventsFeed,
} from './ClusterWidgets';
import { SessionOutputPane } from '../SessionOutputPane';
import { type OutputLine } from '../../lib/session-output';
import { streamCommand, buildStreamCallbacks, nowTimestamp } from '../../lib/command-stream';
import { refreshJobs } from '../jobs/jobStore';
import { UNKNOWN_CAUSE, errorMessage } from '../../lib/errorMessage';

type Props = Readonly<{
  cache: ClusterDataCache;
  expanded: boolean;
}>;

export function ClusterHealth({ cache, expanded }: Props) {
  // Inline output for pod actions (local interaction state)
  const [actionOutput, setActionOutput] = useState<OutputLine[]>([]);
  const [actionRunning, setActionRunning] = useState(false);
  const outputRef = useRef<HTMLDivElement>(null);
  const [confirmDialog, confirm] = useConfirmDialog();

  const callbacks = buildStreamCallbacks(setActionOutput);

  const handlePodAction = useCallback(async (action: string, pod: ProblemPod) => {
    if (actionRunning) return;
    if (action === 'delete') {
      const confirmed = await confirm({
        title: 'Delete pod',
        description: `Delete pod "${pod.name}" in namespace "${pod.namespace}"?`,
        confirmLabel: 'Delete',
        variant: 'destructive',
      });
      if (!confirmed) return;
    }
    setActionRunning(true);
    let cmd = '';
    switch (action) {
      case 'logs':
        cmd = `kubectl logs ${pod.name} -n ${pod.namespace} --tail=100`;
        break;
      case 'describe':
        cmd = `kubectl describe pod ${pod.name} -n ${pod.namespace}`;
        break;
      case 'delete':
        cmd = `kubectl delete pod ${pod.name} -n ${pod.namespace}`;
        break;
      default:
        setActionRunning(false);
        return;
    }

    setActionOutput(prev => [...prev, { text: `$ ${cmd}`, stream: 'command', timestamp: nowTimestamp() }]);
    try {
      await streamCommand({
        command: cmd,
        repo: '/tmp',
        ...callbacks,
        onJob: () => void refreshJobs(),
      });
    } catch (err) {
      setActionOutput(prev => [...prev, { text: `Error: ${errorMessage(err, UNKNOWN_CAUSE)}`, stream: 'stderr' }]);
    } finally {
      setActionRunning(false);
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [actionRunning]);

  if (!cache.loaded) {
    return (
      <div className="flex-1 overflow-y-auto px-4 py-3 space-y-3">
        <div className="flex items-center gap-2 text-[var(--arc-text-secondary)] mb-2">
          <Loader2 className="w-4 h-4 animate-spin" />
          <span className="text-xs">Loading health data...</span>
        </div>
        {[1, 2, 3].map(i => <Skeleton key={i} className="h-20 w-full" />)}
      </div>
    );
  }

  if (cache.health && !cache.health.available) {
    return (
      <div className="flex-1 overflow-y-auto">
        <KubectlMissingBanner message={cache.health.error || 'kubectl not found'} />
      </div>
    );
  }

  const pods = cache.problemPods;
  const nodes = cache.nodeResources;
  const events = cache.events;
  const hasPodProblems = pods.length > 0;

  // Expanded: two-column layout. Narrow: stacked.
  if (expanded) {
    return (
      <div className="flex-1 overflow-y-auto flex gap-3 px-4 py-3">
        {confirmDialog}
        <div className="flex-1 space-y-3 min-w-0">
          <Section title="Problem Pods">
            {hasPodProblems ? (
              <div className="space-y-2">
                {pods.map(pod => <ProblemPodCard key={`${pod.namespace}/${pod.name}`} pod={pod} onAction={handlePodAction} />)}
              </div>
            ) : (
              <div className="text-[11px] text-[var(--arc-accent-green)] text-center py-4">All pods healthy ✓</div>
            )}
          </Section>
          <Section title="Warning Events">
            <WarningEventsFeed events={events} />
          </Section>
          {actionOutput.length > 0 && (
            <Section title="Output">
              <div className="h-[400px] min-h-[200px] overflow-hidden rounded border border-[var(--arc-border)]">
                <SessionOutputPane
                  output={actionOutput}
                  running={actionRunning}
                  emptyMessage=""
                  outputRef={outputRef}
                />
              </div>
            </Section>
          )}
        </div>
        <div className="w-64 shrink-0 space-y-3">
          <Section title="Node Resources">
            {nodes.length > 0 ? (
              <div className="space-y-3">
                {nodes.map(n => <NodeResourceBar key={n.name} node={n} />)}
              </div>
            ) : (
              <div className="text-[11px] text-[var(--arc-text-secondary)] text-center py-4">No resource data</div>
            )}
          </Section>
        </div>
      </div>
    );
  }

  // Narrow: unified attention feed
  return (
    <div className="flex-1 overflow-y-auto px-4 py-3 space-y-3">
      {confirmDialog}
      <Section title="Problem Pods">
        {hasPodProblems ? (
          <div className="space-y-2">
            {pods.map(pod => <ProblemPodCard key={`${pod.namespace}/${pod.name}`} pod={pod} onAction={handlePodAction} />)}
          </div>
        ) : (
          <div className="text-[11px] text-[var(--arc-accent-green)] text-center py-4">All pods healthy ✓</div>
        )}
      </Section>
      <Section title="Node Resources">
        {nodes.length > 0 ? (
          <div className="space-y-3">
            {nodes.map(n => <NodeResourceBar key={n.name} node={n} />)}
          </div>
        ) : (
          <div className="text-[11px] text-[var(--arc-text-secondary)] text-center py-4">No resource data</div>
        )}
      </Section>
      <Section title="Warning Events">
        <WarningEventsFeed events={events} />
      </Section>
      {actionOutput.length > 0 && (
        <Section title="Output">
          <div className="h-[300px] min-h-[150px] overflow-hidden rounded border border-[var(--arc-border)]">
            <SessionOutputPane
              output={actionOutput}
              running={actionRunning}
              emptyMessage=""
              outputRef={outputRef}
            />
          </div>
        </Section>
      )}
    </div>
  );
}

function Section({ title, children }: Readonly<{ title: string; children: React.ReactNode }>) {
  return (
    <div>
      <div className="text-[10px] uppercase tracking-wider text-[var(--arc-text-secondary)] font-medium mb-2">{title}</div>
      {children}
    </div>
  );
}
