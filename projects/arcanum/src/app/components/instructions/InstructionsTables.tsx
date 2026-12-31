import type { ReactNode } from 'react';
import { headlineTool } from '../../views/familiars/instructionsSummary';
import type { InstructionsTablesProps } from '../../views/familiars/InstructionsTab';
import { REPOS_LABEL, ReposTable } from './ReposTable';
import { USER_FILES_LABEL, UserFilesTable } from './UserFilesTable';

function Titled({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section>
      <h2 className="mb-1 text-sm font-semibold text-[var(--arc-text-primary)]">{title}</h2>
      {children}
    </section>
  );
}

/** The two tables of the Instructions tab. */
export function InstructionsTables({ report, repos, kind, selected, onSelect, onOpenFile }: Readonly<InstructionsTablesProps>) {
  return (
    <div className="flex flex-col gap-5">
      <Titled title={USER_FILES_LABEL}>
        <UserFilesTable report={report} kind={kind} selected={selected} onSelect={onSelect} onOpenFile={onOpenFile} />
      </Titled>
      <Titled title={REPOS_LABEL}>
        <ReposTable
          report={report}
          repos={repos}
          kind={kind}
          selected={selected}
          onSelect={onSelect}
          tool={headlineTool(report)}
        />
      </Titled>
    </div>
  );
}
