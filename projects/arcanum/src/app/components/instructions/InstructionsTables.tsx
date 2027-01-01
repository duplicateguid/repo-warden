import type { ReactNode } from 'react';
import type { InstructionsReport } from '../../api/client';
import type { InstructionsTablesProps } from '../../views/familiars/InstructionsTab';
import { hasBothTools, isIgnored, repoFindings, TOOL_LABELS } from './instructionRows';
import { REPOS_LABEL, ReposTable } from './ReposTable';
import { USER_FILES_LABEL, UserFilesTable } from './UserFilesTable';

function Titled({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section>
      <h2 className="mb-1 text-center text-[11px] font-semibold uppercase tracking-[0.1em] text-[var(--arc-text-secondary)]">
        {title}
      </h2>
      {children}
    </section>
  );
}

/** `Your instructions (8 files)`, saying whose where the other tool's are set apart. */
export function userFilesTitle(report: InstructionsReport): string {
  const count = report.files.filter((file) => file.repoId === '' && !isIgnored(report, file)).length;
  const reader = hasBothTools(report) ? ` read by ${TOOL_LABELS[report.activeTool]}` : '';
  return `${USER_FILES_LABEL} (${count} ${count === 1 ? 'file' : 'files'}${reader})`;
}

/** `Repositories (13, 11 with findings)`. */
export function reposTitle({ repos, findings }: InstructionsReport): string {
  const withFindings = repos.filter((repo) => repoFindings(findings, repo).length > 0).length;
  return `${REPOS_LABEL} (${repos.length}, ${withFindings} with findings)`;
}

/** The two tables of the Instructions tab. */
export function InstructionsTables({
  report,
  repos,
  kind,
  selected,
  onSelect,
  onOpenFile,
  ignoredOpen,
  onToggleIgnored,
}: Readonly<InstructionsTablesProps>) {
  return (
    <div className="flex flex-col gap-5">
      <Titled title={userFilesTitle(report)}>
        <UserFilesTable
          report={report}
          kind={kind}
          selected={selected}
          onSelect={onSelect}
          onOpenFile={onOpenFile}
          ignoredOpen={ignoredOpen}
          onToggleIgnored={onToggleIgnored}
        />
      </Titled>
      <Titled title={reposTitle(report)}>
        <ReposTable
          report={report}
          repos={repos}
          kind={kind}
          selected={selected}
          onSelect={onSelect}
          tool={report.activeTool}
        />
      </Titled>
    </div>
  );
}
