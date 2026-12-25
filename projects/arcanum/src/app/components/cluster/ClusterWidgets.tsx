import { useMemo, useState } from 'react';
import { CheckCircle, AlertTriangle, XCircle, Info } from 'lucide-react';
import type {
  ClusterHealthResponse,
  ClusterSeverity,
  ProblemPod,
  NodeResource,
  WarningEvent,
  ChartMapping,
  HelmRelease,
  DeployDrift,
} from './types';
import { computeSeverity, CLUSTER_COLORS } from './types';
import { Skeleton } from '@loom/ui/skeleton';

// ── Hero Banner ──────────────────────────────────────────────────

const SEVERITY_CONFIG: Record<ClusterSeverity, { icon: typeof CheckCircle; color: string; bg: string }> = {
  healthy: { icon: CheckCircle, color: CLUSTER_COLORS.healthy, bg: `${CLUSTER_COLORS.healthy}15` },
  warning: { icon: AlertTriangle, color: CLUSTER_COLORS.warning, bg: `${CLUSTER_COLORS.warning}15` },
  critical: { icon: XCircle, color: CLUSTER_COLORS.critical, bg: `${CLUSTER_COLORS.critical}15` },
};

function heroMessage(health: ClusterHealthResponse): string {
  if (!health.available) return 'Cluster data unavailable';
  const { pods, nodes } = health;
  if (pods.failed > 0) {
    const parts = [`${pods.failed} pod${pods.failed > 1 ? 's' : ''} failing`];
    if (nodes.ready < nodes.total) parts.push(`${nodes.total - nodes.ready} node${nodes.total - nodes.ready > 1 ? 's' : ''} not ready`);
    return parts.join(', ');
  }
  if (pods.pending > 0) return `${pods.pending} pod${pods.pending > 1 ? 's' : ''} pending`;
  if (nodes.ready < nodes.total) return `${nodes.total - nodes.ready} node${nodes.total - nodes.ready > 1 ? 's' : ''} not ready`;
  return 'All systems healthy';
}

export function HeroBanner({ health, onNavigate }: Readonly<{ health: ClusterHealthResponse; onNavigate?: (tab: string) => void }>) {
  const severity = computeSeverity(health);
  const cfg = SEVERITY_CONFIG[severity];
  const Icon = cfg.icon;
  const interactive = severity !== 'healthy';
  const goToHealth = () => onNavigate?.('health');
  const content = (
    <div className="flex items-center gap-2">
      <Icon className="w-3.5 h-3.5 shrink-0" />
      <span>{heroMessage(health)}</span>
      {severity !== 'healthy' && <span className="ml-auto text-[10px] opacity-70">View in Health →</span>}
    </div>
  );

  if (interactive) {
    return (
      <button
        type="button"
        className="mx-4 mt-3 px-3 py-2 rounded-sm text-[11px] transition-colors cursor-pointer w-[calc(100%-2rem)] text-left"
        style={{ backgroundColor: cfg.bg, color: cfg.color, borderLeft: `2px solid ${cfg.color}` }}
        onClick={goToHealth}
      >
        {content}
      </button>
    );
  }

  return (
    <div
      className="mx-4 mt-3 px-3 py-2 rounded-sm text-[11px] transition-colors cursor-default"
      style={{ backgroundColor: cfg.bg, color: cfg.color, borderLeft: `2px solid ${cfg.color}` }}
    >
      {content}
    </div>
  );
}

// ── Triptych Status Bar ──────────────────────────────────────────

function TriptychCard({ label, primary, secondary, barParts }: Readonly<{
  label: string;
  primary: string;
  secondary?: string;
  barParts?: { pct: number; color: string }[];
}>) {
  return (
    <div className="bg-[var(--arc-bg-surface)] border border-[var(--arc-bg-hover)] rounded-sm p-2.5 min-w-0">
      <div className="text-[9px] uppercase tracking-wider text-[var(--arc-text-secondary)] font-medium mb-1">{label}</div>
      <div className="text-[var(--arc-text-primary)] font-semibold text-sm leading-tight">{primary}</div>
      {secondary && <div className="text-[10px] text-[var(--arc-text-secondary)] mt-0.5">{secondary}</div>}
      {!!barParts?.length && (
        <div className="flex h-1 mt-1.5 rounded-full overflow-hidden bg-[var(--arc-bg-deep)]">
          {barParts.map((p) => (
            <div key={`${p.color}-${p.pct}`} style={{ width: `${p.pct}%`, backgroundColor: p.color }} />
          ))}
        </div>
      )}
    </div>
  );
}

export function Triptych({ health, deploys }: Readonly<{ health: ClusterHealthResponse; deploys?: { today: number; failed: number } }>) {
  const { nodes, pods } = health;
  const total = pods.total || 1;
  let deploySecondary: string | undefined;
  if (deploys && deploys.failed > 0) {
    deploySecondary = `✗ ${deploys.failed} failed`;
  } else if (deploys) {
    deploySecondary = '✓ all ok';
  }

  return (
    <div className="grid grid-cols-3 gap-2 px-4 py-3">
      <TriptychCard
        label="Nodes"
        primary={`${nodes.ready}/${nodes.total}`}
        barParts={[{ pct: (nodes.ready / Math.max(nodes.total, 1)) * 100, color: nodes.ready === nodes.total ? CLUSTER_COLORS.healthy : CLUSTER_COLORS.warning }]}
      />
      <TriptychCard
        label="Pods"
        primary={`${pods.running}`}
        secondary={pods.pending + pods.failed > 0 ? `${pods.pending} pending · ${pods.failed} failed` : undefined}
        barParts={[
          { pct: (pods.running / total) * 100, color: CLUSTER_COLORS.healthy },
          { pct: (pods.pending / total) * 100, color: CLUSTER_COLORS.warning },
          { pct: (pods.failed / total) * 100, color: CLUSTER_COLORS.critical },
        ]}
      />
      <TriptychCard
        label="Deploys"
        primary={deploys ? `${deploys.today}` : '—'}
        secondary={deploySecondary}
      />
    </div>
  );
}

export function TriptychSkeleton() {
  return (
    <div className="grid grid-cols-3 gap-2 px-4 py-3">
      {[1, 2, 3].map(i => (
        <div key={i} className="bg-[var(--arc-bg-surface)] border border-[var(--arc-bg-hover)] rounded-sm p-2.5">
          <Skeleton className="h-2.5 w-12 mb-2" />
          <Skeleton className="h-4 w-10" />
        </div>
      ))}
    </div>
  );
}

// ── Kubectl Missing Banner ───────────────────────────────────────

export function KubectlMissingBanner({ message }: Readonly<{ message?: string }>) {
  return (
    <div className="mx-4 mt-3 px-3 py-2 rounded-sm bg-[var(--arc-accent-blue)]/10 border border-[var(--arc-accent-blue)]/30 text-[11px] text-[var(--arc-accent-blue)]">
      <div className="flex items-center gap-2">
        <Info className="w-3.5 h-3.5 shrink-0" />
        <span>{message || 'kubectl not found — install kubectl for cluster health data'}</span>
      </div>
    </div>
  );
}

// ── Your Apps Section ────────────────────────────────────────────

export function YourApps({ charts }: Readonly<{
  charts: ChartMapping[];
}>) {
  // Group charts by repo once per charts change rather than rebuilding the Map
  // on every render. Hooks must run before the early return below.
  const groups = useMemo(() => {
    const m = new Map<string, ChartMapping[]>();
    for (const c of charts) {
      const existing = m.get(c.repoName) || [];
      existing.push(c);
      m.set(c.repoName, existing);
    }
    return m;
  }, [charts]);

  if (charts.length === 0) return null;

  return (
    <div className="px-4 py-2">
      <div className="text-[10px] uppercase tracking-wider text-[var(--arc-text-secondary)] font-medium mb-2">Your Apps</div>
      <div className="space-y-1.5">
        {Array.from(groups.entries()).map(([repoName, repoCharts]) => (
          <RepoChartCard key={repoName} repoName={repoName} charts={repoCharts} />
        ))}
      </div>
    </div>
  );
}

function RepoChartCard({ repoName, charts }: Readonly<{ repoName: string; charts: ChartMapping[] }>) {
  const [expanded, setExpanded] = useState(false);

  return (
    <div className="bg-[var(--arc-bg-surface)] border border-[var(--arc-bg-hover)] rounded-sm">
      <button
        onClick={() => setExpanded(!expanded)}
        className="w-full flex items-center gap-2 px-3 py-2 text-left text-[12px] hover:bg-[var(--arc-bg-hover)]/50 transition-colors"
      >
        <span className="text-[var(--arc-text-muted)]">{expanded ? '▾' : '▸'}</span>
        <span className="text-[var(--arc-accent-cyan)]">📦</span>
        <span className="text-[var(--arc-text-primary)] font-medium">{repoName}</span>
        <span className="ml-auto text-[10px] text-[var(--arc-text-secondary)]">{charts.length} chart{charts.length > 1 ? 's' : ''}</span>
      </button>
      {expanded && (
        <div className="px-3 pb-2 space-y-1">
          {charts.map(c => (
            <div key={c.chartName} className="flex items-center gap-2 text-[11px] text-[var(--arc-text-secondary)] pl-4">
              <span className="text-[var(--arc-text-muted)]">├──</span>
              <span>{c.chartName}</span>
              {c.chartVersion && <span className="text-[var(--arc-text-secondary)]">v{c.chartVersion}</span>}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

// ── Problem Pod Card ─────────────────────────────────────────────

export function ProblemPodCard({ pod, onAction }: Readonly<{
  pod: ProblemPod;
  onAction?: (action: string, pod: ProblemPod) => void;
}>) {
  const isCrashLoop = pod.reason === 'CrashLoopBackOff';
  const isCritical = ['CrashLoopBackOff', 'Error', 'OOMKilled'].includes(pod.reason);

  return (
    <div className="bg-[var(--arc-bg-surface)] border border-[var(--arc-bg-hover)] rounded-sm p-3 space-y-1.5">
      <div className="flex items-center gap-2">
        <span style={{ color: isCritical ? CLUSTER_COLORS.critical : CLUSTER_COLORS.warning }}>
          {isCritical ? '✗' : '⚠'}
        </span>
        <span className="text-[var(--arc-text-primary)] text-[12px] font-medium truncate">{pod.name}</span>
        <span className="text-[10px] px-1.5 py-0.5 rounded-sm bg-[var(--arc-bg-hover)] text-[var(--arc-text-secondary)]">{pod.namespace}</span>
      </div>
      <div className="text-[11px] text-[var(--arc-text-secondary)] space-y-0.5 ml-5">
        <div><span className="text-[var(--arc-text-secondary)]">Status:</span> {pod.reason || pod.status}</div>
        {pod.restarts > 0 && <div><span className="text-[var(--arc-text-secondary)]">Restarts:</span> {pod.restarts}</div>}
        {pod.image && <div><span className="text-[var(--arc-text-secondary)]">Image:</span> <span className="truncate">{pod.image.split('/').pop()}</span></div>}
      </div>
      <div className="flex gap-1.5 ml-5">
        <PodActionButton label="View Logs" onClick={() => onAction?.('logs', pod)} />
        <PodActionButton label="Describe" onClick={() => onAction?.('describe', pod)} />
        {isCrashLoop && <PodActionButton label="Delete Pod" onClick={() => onAction?.('delete', pod)} variant="danger" />}
      </div>
    </div>
  );
}

function PodActionButton({ label, onClick, variant }: Readonly<{ label: string; onClick: () => void; variant?: 'danger' }>) {
  return (
    <button
      onClick={onClick}
      className={`px-2 py-0.5 rounded-sm text-[10px] font-medium transition-colors ${
        variant === 'danger'
          ? 'bg-[var(--arc-accent-red)]/10 text-[var(--arc-accent-red)] hover:bg-[var(--arc-accent-red)]/20'
          : 'bg-[var(--arc-bg-hover)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-border)] hover:text-[var(--arc-text-primary)]'
      }`}
    >
      {label}
    </button>
  );
}

// ── Node Resource Bar ────────────────────────────────────────────

function resourceColor(pct: number): string {
  if (pct >= 85) return CLUSTER_COLORS.critical;
  if (pct >= 60) return CLUSTER_COLORS.warning;
  return CLUSTER_COLORS.healthy;
}

export function NodeResourceBar({ node }: Readonly<{ node: NodeResource }>) {
  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between text-[11px]">
        <span className="text-[var(--arc-text-primary)] font-medium">{node.name}</span>
        {node.condition && <span className="text-[10px] text-[var(--arc-accent-gold)]">⚠ {node.condition}</span>}
      </div>
      <ResourceBar label="CPU" pct={node.cpuPct} usage={node.cpuUsage} />
      <ResourceBar label="MEM" pct={node.memPct} usage={node.memUsage} />
    </div>
  );
}

function ResourceBar({ label, pct, usage }: Readonly<{ label: string; pct: number; usage: string }>) {
  return (
    <div className="flex items-center gap-2 text-[10px]">
      <span className="text-[var(--arc-text-secondary)] w-7">{label}</span>
      {/* Decorative: the label, the raw usage and the percentage are all text. */}
      <div
        className="flex-1 h-1.5 rounded-full overflow-hidden bg-[var(--arc-bg-deep)]"
        aria-hidden="true"
      >
        <div
          className="h-full rounded-full transition-all"
          style={{ width: `${Math.min(pct, 100)}%`, backgroundColor: resourceColor(pct) }}
        />
      </div>
      <span className="sr-only">{usage}</span>
      <span className="text-[var(--arc-text-secondary)] w-8 text-right">{pct}%</span>
      {pct >= 80 && (
        <>
          <span className="text-[var(--arc-accent-gold)]" aria-hidden="true">⚠</span>
          <span className="sr-only">Above 80 percent</span>
        </>
      )}
    </div>
  );
}

// ── Warning Events Feed ──────────────────────────────────────────

export function WarningEventsFeed({ events }: Readonly<{ events: WarningEvent[] }>) {
  const [showOld, setShowOld] = useState(false);

  if (events.length === 0) {
    return <div className="text-[11px] text-[var(--arc-text-secondary)] text-center py-4">No warning events</div>;
  }

  // Split into recent (< 1hr) and old
  const now = Date.now();
  const oneHour = 60 * 60 * 1000;
  const recent = events.filter(e => {
    const ts = new Date(e.lastSeen).getTime();
    return now - ts < oneHour;
  });
  const old = events.filter(e => {
    const ts = new Date(e.lastSeen).getTime();
    return now - ts >= oneHour;
  });

  return (
    <div className="space-y-1">
      {recent.map((e) => (
        <EventRow key={`${e.namespace}-${e.type}-${e.reason}-${e.object}-${e.firstSeen}-${e.lastSeen}`} event={e} />
      ))}
      {old.length > 0 && !showOld && (
        <button
          onClick={() => setShowOld(true)}
          className="text-[10px] text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)] pl-2 transition-colors"
        >
          ▸ {old.length} older event{old.length > 1 ? 's' : ''}
        </button>
      )}
      {showOld && old.map((e) => (
        <EventRow key={`old-${e.namespace}-${e.type}-${e.reason}-${e.object}-${e.firstSeen}-${e.lastSeen}`} event={e} />
      ))}
    </div>
  );
}

function EventRow({ event }: Readonly<{ event: WarningEvent }>) {
  const age = formatEventAge(event.lastSeen);
  return (
    <div className="flex items-start gap-2 text-[11px] px-2 py-1">
      <span className="text-[var(--arc-accent-gold)] shrink-0">⚠</span>
      <span className="text-[var(--arc-text-secondary)] shrink-0 w-8">{age}</span>
      <span className="text-[var(--arc-text-secondary)] truncate">{event.object} {event.reason}</span>
    </div>
  );
}

function formatEventAge(timestamp: string): string {
  if (!timestamp) return '—';
  const diff = Date.now() - new Date(timestamp).getTime();
  const mins = Math.floor(diff / 60000);
  if (mins < 1) return '<1m';
  if (mins < 60) return `${mins}m`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs}h`;
  return `${Math.floor(hrs / 24)}d`;
}

// ── Helm Timeline ────────────────────────────────────────────────

export function HelmTimeline({ releases }: Readonly<{ releases: HelmRelease[] }>) {
  if (releases.length === 0) {
    return <div className="text-[11px] text-[var(--arc-text-secondary)] text-center py-4">No helm releases found</div>;
  }

  return (
    <div className="space-y-1">
      {releases.slice(0, 20).map((rel) => (
        <div key={`${rel.name}-${rel.revision}`} className="bg-[var(--arc-bg-surface)] border border-[var(--arc-bg-hover)] rounded-sm px-3 py-2">
          <div className="flex items-center gap-2 text-[12px]">
            <span style={{ color: rel.status === 'deployed' ? CLUSTER_COLORS.healthy : CLUSTER_COLORS.critical }}>
              {rel.status === 'deployed' ? '✓' : '✗'}
            </span>
            <span className="text-[var(--arc-text-primary)] font-medium">{rel.name}</span>
            <span className="text-[var(--arc-text-secondary)] text-[10px]">rev {rel.revision}</span>
            <span className="text-[var(--arc-text-secondary)] text-[10px] ml-auto">{rel.app_version}</span>
          </div>
          <div className="text-[10px] text-[var(--arc-text-secondary)] ml-5 mt-0.5">
            {rel.namespace} · {rel.chart}
          </div>
        </div>
      ))}
    </div>
  );
}

// ── Stale Deployments ────────────────────────────────────────────

export function StaleDeploys({ drifts }: Readonly<{ drifts: DeployDrift[] }>) {
  if (drifts.length === 0) return null;

  return (
    <div className="px-4 py-2">
      <div className="text-[10px] uppercase tracking-wider text-[var(--arc-accent-gold)] font-medium mb-2">
        ⚠ Stale Deployments — {drifts.length} repo{drifts.length > 1 ? 's' : ''}
      </div>
      <div className="space-y-1.5">
        {drifts.map(d => (
          <div key={d.chartName} className="bg-[var(--arc-bg-surface)] border border-[var(--arc-accent-gold)]/30 rounded-sm px-3 py-2">
            <div className="text-[12px] text-[var(--arc-text-primary)] font-medium">📦 {d.repoName}</div>
            <div className="text-[11px] text-[var(--arc-text-secondary)] ml-5 mt-0.5">
              deployed: <span className="text-[var(--arc-accent-red)]">{d.deployedVersion}</span> · repo: <span className="text-[var(--arc-accent-green)]">{d.repoVersion}</span>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
