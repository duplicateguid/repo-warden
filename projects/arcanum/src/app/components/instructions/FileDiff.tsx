/**
 * One file of a proposal: its name and what happens to it, what the user has to
 * know before approving it, and the diff.
 */
import type { ReactNode } from 'react';
import type { InstructionProposalAction, InstructionProposalChange } from '../../api/client';
import { diffCounts, diffLines, type DiffLine, type DiffLineKind } from './diffLines';
import { Visible } from './hiddenText';
import { repoName, type RepoNames } from './instructionRows';

export const NO_DIFF = 'There is no text to show.';
export const MORE_RISKS = 'There are more such lines than are listed.';

const MARKS: Record<DiffLineKind, string> = { context: ' ', added: '+', removed: '-', hunk: '', note: '' };

const tint = (token: string) => `bg-[color-mix(in_srgb,var(${token})_14%,transparent)]`;
const ROW: Record<DiffLineKind, string> = {
  context: 'text-[var(--arc-text-primary)]',
  added: `${tint('--arc-accent-green')} text-[var(--arc-text-primary)]`,
  removed: `${tint('--arc-accent-red')} text-[var(--arc-text-primary)]`,
  hunk: 'text-[var(--arc-text-muted)]',
  note: 'text-[var(--arc-text-muted)]',
};

const NOTE = 'px-2.5 py-1.5 text-xs text-[var(--arc-text-primary)] border-b border-[var(--arc-border)]';

function summary(action: InstructionProposalAction, lines: ReadonlyArray<DiffLine>): string {
  const { added, removed } = diffCounts(lines);
  if (action === 'create') return `new file · ${added} ${added === 1 ? 'line' : 'lines'}`;
  if (action === 'remove') return 'removed';
  return `+${added} −${removed}`;
}

function Line({ kind, text }: Readonly<DiffLine>) {
  return (
    <div className={`flex ${ROW[kind]}`} data-kind={kind}>
      <span className="w-[18px] flex-none select-none text-center">{MARKS[kind]}</span>
      {/* Shown left to right in the order of the file, and never cut. Only a word longer than the line is broken. */}
      <span className="min-w-0 flex-1 whitespace-pre-wrap [overflow-wrap:anywhere] [direction:ltr] [unicode-bidi:bidi-override]">
        <Visible text={text} />
      </span>
    </div>
  );
}

function Note({ children, alert = false }: Readonly<{ children: ReactNode; alert?: boolean }>) {
  return (
    <p role={alert ? 'alert' : undefined} className={`break-words ${NOTE}`}>
      {children}
    </p>
  );
}

function Notes({ change, repos }: Readonly<{ change: InstructionProposalChange; repos: RepoNames }>) {
  const { realPath, realRepoId, problem, risks, risksCut, copyPath } = change;
  return (
    <>
      {realPath && (
        <Note>
          This file is reached by a link. The file that really changes is{' '}
          <code className="break-all">
            <Visible text={realPath} />
          </code>
          {realRepoId && (
            <>
              {' '}
              in the repository <Visible text={repoName(repos, realRepoId)} />, where it is left uncommitted
            </>
          )}
          .
        </Note>
      )}
      {problem && (
        <Note alert>
          <Visible text={problem} />
        </Note>
      )}
      {risks.map((risk) => (
        <Note key={risk.line} alert>
          Risk: line {risk.line} of the new text looks like it holds {risk.what}.
        </Note>
      ))}
      {risksCut && <Note alert>{MORE_RISKS}</Note>}
      {copyPath && (
        <Note>
          The old text is kept at{' '}
          <code className="break-all">
            <Visible text={copyPath} />
          </code>
          .
        </Note>
      )}
    </>
  );
}

export function FileDiff({ change, repos }: Readonly<{ change: InstructionProposalChange; repos: RepoNames }>) {
  const lines = diffLines(change.diff);
  return (
    <section aria-label={change.path} className="shrink-0 overflow-hidden rounded-lg border border-[var(--arc-border)]">
      <header className="flex flex-wrap justify-between gap-x-2.5 border-b border-[var(--arc-border)] bg-[var(--arc-bg-surface)] px-2.5 py-1.5 text-xs">
        <h3 className="min-w-0 break-all font-mono">
          <Visible text={change.path} />
        </h3>
        <span className="whitespace-nowrap text-[var(--arc-text-muted)]">{summary(change.action, lines)}</span>
      </header>
      <Notes change={change} repos={repos} />
      <div className="py-1.5 font-mono text-[11.5px] leading-[1.6]">
        {lines.length === 0 && <p className="px-2.5 text-[var(--arc-text-muted)]">{NO_DIFF}</p>}
        {lines.map((line, index) => (
          // eslint-disable-next-line react/no-array-index-key -- the lines of a diff never move
          <Line key={index} {...line} />
        ))}
      </div>
    </section>
  );
}
