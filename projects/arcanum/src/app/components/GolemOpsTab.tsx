import { useState, useEffect, useCallback, useRef } from 'react';
import { Hammer, Rocket, ShieldCheck, ChevronDown } from 'lucide-react';
import type { Repository } from './RepoCard';
import { api, type GolemCluster } from '../api/client';
import { Checkbox } from './Checkbox';
import { SessionOutputPane } from './SessionOutputPane';
import { refreshJobs } from './jobs/jobStore';
import { useSessionOutput } from '../hooks/useSessionOutput';
import { useResumedCommand } from '../hooks/useResumedCommand';
import { streamCommand, followCommand, buildStreamCallbacks, nowTimestamp, resumedCommandLine, type StreamResult } from '../lib/command-stream';
import type { OutputLine } from '../lib/session-output';
import { UNKNOWN_CAUSE, errorMessage } from '../lib/errorMessage';

interface CommandDef {
  label: string;
  command: string;
}

const buildCommands: CommandDef[] = [
  { label: 'Build All', command: 'gol build' },
  { label: 'Images', command: 'gol build images' },
  { label: 'Charts', command: 'gol build charts' },
  { label: 'Projects', command: 'gol build projects' },
];

const deployCommands: CommandDef[] = [
  { label: 'Deploy All', command: 'gol deploy' },
  { label: 'Images', command: 'gol deploy images' },
  { label: 'Charts', command: 'gol deploy charts' },
];

const validateCommands: CommandDef[] = [
  { label: 'Validate All', command: 'gol validate' },
  { label: 'Charts', command: 'gol validate charts' },
  { label: 'Security', command: 'gol validate security' },
];

function CommandButton({ def, onClick, disabled }: Readonly<{ def: CommandDef; onClick: (cmd: string) => void; disabled: boolean }>) {
  return (
    <button
      onClick={() => onClick(def.command)}
      disabled={disabled}
      className="px-2.5 py-1.5 rounded-sm text-[11px] font-medium bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-text-primary)] disabled:opacity-40 disabled:cursor-not-allowed transition-all border border-[var(--arc-bg-hover)] whitespace-nowrap"
    >
      {def.label}
    </button>
  );
}

export function GolemOpsTab({ repo }: Readonly<{ repo: Repository }>) {
  const [skipValidation, setSkipValidation] = useState(false);
  const [clusters, setClusters] = useState<GolemCluster[]>([]);
  const [activeCluster, setActiveCluster] = useState('');
  const [selectedCluster, setSelectedCluster] = useState('');

  const sessionOutput = useSessionOutput({ repoId: repo.id, tabName: 'golem' });
  const { output, setOutput, running, setRunning, isLoading, appendEntry, handleClear, handleOutputClick, outputRef, handleScroll } = sessionOutput;
  const callbacks = buildStreamCallbacks(setOutput);

  useEffect(() => {
    api.getGolemClusters()
      .then((data) => {
        setClusters(data.clusters || []);
        setActiveCluster(data.active || '');
        setSelectedCluster(data.active || '');
      })
      .catch(() => { /* golem not configured — that's fine */ });
  }, []);

  // Read by the look for a command to resume, which outlasts a render.
  const busy = useRef(false);

  const show = async (command: string, source: string, line: OutputLine, stream: () => Promise<StreamResult>) => {
    busy.current = true;
    setOutput(prev => [...prev, line]);
    setRunning(true);
    try {
      const result = await stream();
      // Without an ID the command never finished, and the server recorded nothing.
      if (result.entryId) appendEntry({
        id: result.entryId,
        timestamp: new Date().toISOString(),
        tab: 'golem',
        command,
        output: result.output,
        exit_code: result.exitCode,
        duration: result.duration,
        source,
      });
    } catch (err) {
      setOutput(prev => [...prev, { text: `Error: ${errorMessage(err, UNKNOWN_CAUSE)}`, stream: 'stderr' }]);
    } finally {
      busy.current = false;
      setRunning(false);
    }
  };

  // A job does not say what started it. Only this tab runs commands in a repository.
  useResumedCommand({
    repoId: repo.id,
    picks: () => !busy.current,
    resume: (job, signal) => show(job.label, '', resumedCommandLine(job), () => followCommand({ job, signal, ...callbacks })),
  });

  const runCommand = useCallback(async (baseCmd: string) => {
    if (running) return;

    let cmd = baseCmd;
    if (skipValidation && (baseCmd.startsWith('gol build') || baseCmd.startsWith('gol deploy'))) {
      cmd += ' --skip-validation';
    }
    if (baseCmd.startsWith('gol deploy') && selectedCluster) {
      cmd += ` --cluster ${selectedCluster}`;
    }

    const action = baseCmd.replace('gol ', '').replaceAll(' ', ':');
    const source = `golem:${action}`;

    await show(cmd, source, { text: `$ ${cmd}`, stream: 'command', timestamp: nowTimestamp() }, () => streamCommand({
      command: cmd,
      repo: repo.path,
      tab: 'golem',
      source,
      ...callbacks,
      onJob: () => void refreshJobs(),
    }));
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [running, skipValidation, selectedCluster, repo.path]);

  return (
    <div className="flex flex-col h-full">
      {/* Command Controls */}
      <div className="p-4 space-y-4 border-b border-[var(--arc-border)] overflow-y-auto" style={{ maxHeight: '45%' }}>
        {/* Skip Validation toggle */}
        <label className="flex items-center gap-2 cursor-pointer select-none">
          <Checkbox
            checked={skipValidation}
            onChange={(e) => setSkipValidation(e.target.checked)}
          />
          <span className="text-[11px] text-[var(--arc-text-secondary)]">Skip Validation</span>
        </label>

        {/* Build */}
        <div>
          <div className="flex items-center gap-1.5 mb-2">
            <Hammer className="w-3.5 h-3.5 text-[var(--arc-accent-gold)]" />
            <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium">Build</span>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {buildCommands.map(cmd => (
              <CommandButton key={cmd.command} def={cmd} onClick={runCommand} disabled={running} />
            ))}
          </div>
        </div>

        {/* Deploy */}
        <div>
          <div className="flex items-center gap-1.5 mb-2">
            <Rocket className="w-3.5 h-3.5 text-[var(--arc-accent-cyan)]" />
            <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium">Deploy</span>
            {clusters.length > 0 && (
              <div className="ml-auto flex items-center gap-1.5">
                <span className="text-[10px] text-[var(--arc-text-muted)]">cluster:</span>
                <div className="relative">
                  <select
                    value={selectedCluster}
                    onChange={(e) => setSelectedCluster(e.target.value)}
                    className="appearance-none bg-[var(--arc-bg-surface)] text-[var(--arc-text-primary)] text-[11px] border border-[var(--arc-bg-hover)] rounded-sm pl-2 pr-6 py-1 focus:outline-none focus:border-[var(--arc-accent-blue)]"
                  >
                    {clusters.map(c => (
                      <option key={c.name} value={c.name}>
                        {c.name}{c.name === activeCluster ? ' (active)' : ''}
                      </option>
                    ))}
                  </select>
                  <ChevronDown className="w-3 h-3 text-[var(--arc-text-muted)] absolute right-1.5 top-1/2 -translate-y-1/2 pointer-events-none" />
                </div>
              </div>
            )}
          </div>
          <div className="flex flex-wrap gap-1.5">
            {deployCommands.map(cmd => (
              <CommandButton key={cmd.command} def={cmd} onClick={runCommand} disabled={running} />
            ))}
          </div>
        </div>

        {/* Validate */}
        <div>
          <div className="flex items-center gap-1.5 mb-2">
            <ShieldCheck className="w-3.5 h-3.5 text-[var(--arc-accent-green)]" />
            <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium">Validate</span>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {validateCommands.map(cmd => (
              <CommandButton key={cmd.command} def={cmd} onClick={runCommand} disabled={running} />
            ))}
          </div>
        </div>
      </div>

      <SessionOutputPane
        output={output}
        running={running}
        isLoading={isLoading}
        emptyMessage={<>Select a command above to run it against <span className="text-[var(--arc-text-primary)]">{repo.name}</span></>}
        onExpand={handleOutputClick}
        onScroll={handleScroll}
        outputRef={outputRef}
        onClear={handleClear}
      />
    </div>
  );
}
