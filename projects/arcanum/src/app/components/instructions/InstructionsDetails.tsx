/**
 * The details of the selected repository or file, always shown beside the
 * tables: for a repository what a session there starts with, its files and its
 * findings; for a file its facts, the file it links to and its findings.
 *
 * The pane's ground, border and shadow are the skin stylesheets'.
 */
import { Fragment, type ReactNode } from 'react';
import { cn } from '@loom/utils';
import type { InstructionFile, InstructionFinding, InstructionRepo, InstructionsReport } from '../../api/client';
import { formatRelativeTime } from '../../lib/relativeTime';
import type { InstructionsPaneProps } from '../../views/familiars/InstructionsTab';
import { FileName, KindName } from './cells';
import { IgnoredToggle, readerLoads } from './IgnoredSection';
import {
  aboutTokens,
  fileFindings,
  filesOf,
  isIgnored,
  LOADS_LABELS,
  repoFindings,
  repoName,
  TOOL_LABELS,
  type RepoNames,
} from './instructionRows';
import { NO_INSTRUCTIONS } from './ReposTable';

export const DETAILS_LABEL = 'Instruction details';
export const NOTHING_SELECTED = 'Nothing is selected.';
export const NO_FINDINGS = 'No findings';

const MUTED = 'text-[var(--arc-text-muted)]';

function Section({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section aria-label={title} className="mt-3 border-t border-[var(--arc-border)] pt-2">
      <h3 className={`mb-1 text-[11px] font-semibold uppercase tracking-[0.06em] ${MUTED}`}>{title}</h3>
      {children}
    </section>
  );
}

/** A label and what it says; an entry that says nothing is left out. */
type Entry = readonly [label: string, value: ReactNode];

function Entries({ entries }: Readonly<{ entries: ReadonlyArray<Entry> }>) {
  return (
    <dl className="grid grid-cols-[max-content_minmax(0,1fr)] gap-x-3 gap-y-1">
      {entries
        .filter(([, value]) => Boolean(value))
        .map(([label, value]) => (
          <Fragment key={label}>
            <dt className={MUTED}>{label}</dt>
            <dd className="min-w-0 break-words">{value}</dd>
          </Fragment>
        ))}
    </dl>
  );
}

function Findings({ findings }: Readonly<{ findings: ReadonlyArray<InstructionFinding> }>) {
  return (
    <Section title="Findings">
      {findings.length === 0 && <p className={MUTED}>{NO_FINDINGS}</p>}
      <ul className="flex flex-col gap-2">
        {findings.map((finding) => (
          <li key={finding.id}>
            <KindName kind={finding.kind} />
            <p className="break-words">{finding.text}</p>
          </li>
        ))}
      </ul>
    </Section>
  );
}

/** What a session of the active tool starts with. */
function starts({ activeTool }: InstructionsReport, repo: InstructionRepo): Entry[] {
  return [[TOOL_LABELS[activeTool], `${aboutTokens(repo.tokens[activeTool])} tokens`]];
}

interface OpenProps {
  report: InstructionsReport;
  onOpenFile: (id: string) => void;
}

/** Said of a repository that a limit or the report's time cut short. */
const NOT_IN_FULL = 'Not looked through in full: it may have files and findings that are not listed.';

interface IgnoredProps {
  ignoredOpen: boolean;
  onToggleIgnored: () => void;
}

interface FileListProps {
  files: ReadonlyArray<InstructionFile>;
  /** What is said of a file under its name, before its tokens. */
  loads: (file: InstructionFile) => string;
  onOpenFile: (id: string) => void;
  muted?: boolean;
}

function FileList({ files, loads, onOpenFile, muted }: Readonly<FileListProps>) {
  return (
    <ul className="flex flex-col gap-1">
      {files.map((file) => (
        <li key={file.id}>
          <div className="flex min-w-0">
            <FileName name={file.name} id={file.id} onOpenFile={onOpenFile} muted={muted} />
          </div>
          <p className={MUTED}>
            {loads(file)}, {aboutTokens(file.tokens)} tokens
          </p>
        </li>
      ))}
    </ul>
  );
}

/** A repository's files, those the active tool ignores apart and collapsed. */
function RepoFiles({ report, repo, onOpenFile, ignoredOpen, onToggleIgnored }: Readonly<OpenProps & IgnoredProps & { repo: InstructionRepo }>) {
  const files = filesOf(report, repo);
  const ignored = files.filter((file) => isIgnored(report, file));
  const read = files.filter((file) => !ignored.includes(file));
  return (
    <Section title="Files">
      {files.length === 0 && <p className={MUTED}>{NO_INSTRUCTIONS}</p>}
      <FileList files={read} loads={(file) => LOADS_LABELS[file.loads]} onOpenFile={onOpenFile} />
      {ignored.length > 0 && (
        <>
          <IgnoredToggle tool={report.activeTool} files={ignored} open={ignoredOpen} onToggle={onToggleIgnored} />
          {ignoredOpen && <FileList files={ignored} loads={(file) => readerLoads(file, report.activeTool)} onOpenFile={onOpenFile} muted />}
        </>
      )}
    </Section>
  );
}

function RepoDetails({ repos, ...props }: Readonly<OpenProps & IgnoredProps & { repo: InstructionRepo; repos: RepoNames }>) {
  const { report, repo } = props;
  const sessions = `${repo.sessions30d} Claude ${repo.sessions30d === 1 ? 'session' : 'sessions'} in 30 days`;
  return (
    <>
      <header>
        <h2 className="text-sm font-semibold leading-5 break-words">{repoName(repos, repo.repoId)}</h2>
        {report.homes.claude.found && <p className={MUTED}>{sessions}</p>}
        {repo.partial && <p className={MUTED}>{NOT_IN_FULL}</p>}
      </header>
      <Section title="A session here starts with">
        <Entries entries={starts(report, repo)} />
      </Section>
      <RepoFiles {...props} />
      <Findings findings={repoFindings(report.findings, repo)} />
    </>
  );
}

/** How long ago, or nothing for the server's zero time, as of a dangling link. */
const modified = (at: string) => (Date.parse(at) > 0 ? formatRelativeTime(at) : undefined);

function loadsText({ loads, patterns }: InstructionFile): string {
  return loads === 'paths' && patterns.length > 0 ? `${LOADS_LABELS[loads]}: ${patterns.join(', ')}` : LOADS_LABELS[loads];
}

function fileFacts(file: InstructionFile, repos: RepoNames): Entry[] {
  return [
    ['Repository', file.repoId && repoName(repos, file.repoId)],
    ['Read by', file.tools.map((tool) => TOOL_LABELS[tool]).join(', ')],
    ['Loads', loadsText(file)],
    ['Tokens', aboutTokens(file.tokens)],
    ['Size', `${file.bytes.toLocaleString('en-US')} bytes`],
    ['Modified', modified(file.modifiedAt)],
    ['Links to', file.linkTarget],
  ];
}

function FileDetails({ report, file, repos, onOpenFile }: Readonly<OpenProps & { file: InstructionFile; repos: RepoNames }>) {
  return (
    <>
      <header>
        <h2 className="flex min-w-0 text-sm leading-5">
          <FileName name={file.name} id={file.id} onOpenFile={onOpenFile} />
        </h2>
        <p className={`break-words ${MUTED}`}>{file.dir}</p>
      </header>
      <Section title="File">
        <Entries entries={fileFacts(file, repos)} />
      </Section>
      <Findings findings={fileFindings(report.findings, file.id)} />
    </>
  );
}

function Body({ report, repos, selected, onOpenFile, ignoredOpen, onToggleIgnored }: Readonly<Omit<InstructionsPaneProps, 'className'>>) {
  const repo = report.repos.find((each) => each.repoId === selected);
  if (repo) {
    const ignored = { ignoredOpen, onToggleIgnored };
    return <RepoDetails report={report} repo={repo} repos={repos} onOpenFile={onOpenFile} {...ignored} />;
  }
  const file = report.files.find((each) => each.id === selected);
  if (file) return <FileDetails report={report} file={file} repos={repos} onOpenFile={onOpenFile} />;
  return <p className={MUTED}>{NOTHING_SELECTED}</p>;
}

export function InstructionsDetails({ className, ...props }: Readonly<InstructionsPaneProps>) {
  return (
    <aside aria-label={DETAILS_LABEL} className={cn('arc-surface arc-familiar-pane text-xs', className)}>
      <Body {...props} />
    </aside>
  );
}
