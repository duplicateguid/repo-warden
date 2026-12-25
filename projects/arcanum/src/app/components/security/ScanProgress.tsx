import { useState, useEffect, useRef } from 'react';
import { Loader2, Hammer, Shield, Check, X } from 'lucide-react';
import type { ScanStatus } from './types';

interface ScanProgressProps {
  status: ScanStatus;
  onCancel?: () => void;
}

function formatElapsed(seconds: number): string {
  if (seconds < 60) return `${seconds}s`;
  const mins = Math.floor(seconds / 60);
  const secs = seconds % 60;
  return `${mins}m ${secs}s`;
}

type StepState = 'pending' | 'active' | 'complete';

function getStepStates(status: ScanStatus): { build: StepState; scan: StepState } {
  switch (status) {
    case 'building':
      return { build: 'active', scan: 'pending' };
    case 'scanning':
      return { build: 'complete', scan: 'active' };
    case 'complete':
      return { build: 'complete', scan: 'complete' };
    case 'failed':
    case 'idle':
      return { build: 'pending', scan: 'pending' };
  }
}

function StepIcon({ state, icon: Icon }: Readonly<{ state: StepState; icon: typeof Hammer }>) {
  if (state === 'complete') {
    return <Check className="w-4 h-4 text-[var(--arc-accent-green)]" />;
  }
  if (state === 'active') {
    return <Loader2 className="w-4 h-4 text-[var(--arc-accent-cyan)] animate-spin" />;
  }
  return <Icon className="w-4 h-4 text-[var(--arc-text-muted)]" />;
}

function stepTextClass(state: StepState): string {
  if (state === 'complete') return 'text-[var(--arc-accent-green)]';
  if (state === 'active') return 'text-[var(--arc-accent-cyan)]';
  return 'text-[var(--arc-text-muted)]';
}

export function ScanProgress({ status, onCancel }: Readonly<ScanProgressProps>) {
  const [elapsed, setElapsed] = useState(0);
  const intervalRef = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => {
    setElapsed(0);
    intervalRef.current = setInterval(() => setElapsed((e) => e + 1), 1000);
    return () => {
      if (intervalRef.current) clearInterval(intervalRef.current);
    };
  }, [status]);

  const { build, scan } = getStepStates(status);
  const statusText = status === 'building' ? 'Building artifacts...' : 'Running security scan...';

  return (
    <div className="bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] rounded-md p-4 space-y-3">
      <style>{`
        @keyframes indeterminate {
          0% { transform: translateX(-100%); }
          100% { transform: translateX(400%); }
        }
      `}</style>

      {/* Step indicators */}
      <div className="flex items-center justify-center gap-2">
        <div className={`flex items-center gap-1.5 ${stepTextClass(build)}`}>
          <StepIcon state={build} icon={Hammer} />
          <span className="text-[11px] font-medium">Build</span>
        </div>

        <div className={`w-8 h-px ${scan === 'pending' ? 'bg-[var(--arc-border)]' : 'bg-[var(--arc-accent-green)]'}`} />

        <div className={`flex items-center gap-1.5 ${stepTextClass(scan)}`}>
          <StepIcon state={scan} icon={Shield} />
          <span className="text-[11px] font-medium">Scan</span>
        </div>
      </div>

      {/* Progress bar */}
      <div className="h-1 bg-[var(--arc-bg-alt)] rounded-full overflow-hidden">
        <div
          className="h-full bg-[var(--arc-accent-cyan)] rounded-full"
          style={{
            width: '30%',
            animation: 'indeterminate 1.5s ease-in-out infinite',
          }}
        />
      </div>

      {/* Status text + elapsed + cancel */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <span className="text-[11px] text-[var(--arc-text-secondary)]">{statusText}</span>
          <span className="text-[11px] text-[var(--arc-text-muted)]">{formatElapsed(elapsed)}</span>
        </div>
        {onCancel && (
          <button
            onClick={onCancel}
            className="text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-red)] transition-colors"
            title="Cancel scan"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        )}
      </div>
    </div>
  );
}
