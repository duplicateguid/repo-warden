/**
 * What the Instructions tables and the details pane read from the report: which
 * findings belong to a file or a repository, the rows the finding filter lets
 * through, their order, and how their figures are worded.
 */
import type {
  InstructionFile,
  InstructionFinding,
  InstructionFindingKind,
  InstructionLoads,
  InstructionRepo,
  InstructionTool,
  InstructionsReport,
  Repository,
} from '../../api/client';
import { INSTRUCTION_KINDS } from './kindMeta';

export const TOOL_LABELS: Record<InstructionTool, string> = { claude: 'Claude', copilot: 'Copilot' };
export const LOADS_LABELS: Record<InstructionLoads, string> = {
  always: 'Always',
  paths: 'For paths',
  import: 'Imported',
  local: 'Local',
};

export type RepoNames = ReadonlyArray<Pick<Repository, 'id' | 'name'>>;

export interface FileRow {
  file: InstructionFile;
  findings: ReadonlyArray<InstructionFinding>;
}

export interface RepoRow {
  repo: InstructionRepo;
  name: string;
  files: ReadonlyArray<InstructionFile>;
  findings: ReadonlyArray<InstructionFinding>;
}

/** Whether both tools are set up, so that one of them can ignore what the other reads. */
export const hasBothTools = ({ homes }: InstructionsReport) => homes.claude.found && homes.copilot.found;

export const otherTool = (tool: InstructionTool): InstructionTool => (tool === 'claude' ? 'copilot' : 'claude');

/** Whether only the tool Arcanum is not set to use reads the file, where both are set up. */
export const isIgnored = (report: InstructionsReport, { tools }: InstructionFile) =>
  hasBothTools(report) && tools.length > 0 && !tools.includes(report.activeTool);

/** The report without the findings that concern only the other tool. */
export function activeReport(report: InstructionsReport): InstructionsReport {
  const findings = report.findings.filter(({ tool }) => tool === '' || tool === report.activeTool);
  return { ...report, findings };
}

/** How a file loads, saying how many patterns a path rule has. */
export function loadsLabel({ loads, patterns }: InstructionFile): string {
  if (loads !== 'paths' || patterns.length === 0) return LOADS_LABELS[loads];
  return `${patterns.length} path ${patterns.length === 1 ? 'pattern' : 'patterns'}`;
}

/** `about 1,234`: token counts are estimates. */
export const aboutTokens = (tokens: number) => `about ${tokens.toLocaleString('en-US')}`;

export const repoName = (repos: RepoNames, id: string) => repos.find((repo) => repo.id === id)?.name ?? id;

export const fileFindings = (findings: ReadonlyArray<InstructionFinding>, id: string) =>
  findings.filter((finding) => finding.fileId === id);

/** A repository's own findings and those of its files. */
export function repoFindings(findings: ReadonlyArray<InstructionFinding>, repo: InstructionRepo) {
  const files = new Set(repo.fileIds);
  return findings.filter((finding) => finding.repoId === repo.repoId || files.has(finding.fileId));
}

/** The kinds among the findings, each once with how many, in the filter's order. */
export function kindCounts(findings: ReadonlyArray<InstructionFinding>) {
  return INSTRUCTION_KINDS.map((kind) => ({ kind, count: findings.filter((finding) => finding.kind === kind).length })).filter(
    ({ count }) => count > 0,
  );
}

const ofKind = (findings: ReadonlyArray<InstructionFinding>, kind: InstructionFindingKind | null) =>
  kind === null ? findings : findings.filter((finding) => finding.kind === kind);

const passes = (row: { findings: ReadonlyArray<InstructionFinding> }, kind: InstructionFindingKind | null) =>
  kind === null || row.findings.length > 0;

/** The user's own files, the most findings first. */
export function userFileRows(report: InstructionsReport, kind: InstructionFindingKind | null): FileRow[] {
  const findings = ofKind(report.findings, kind);
  return report.files
    .filter((file) => file.repoId === '' && !isIgnored(report, file))
    .map((file) => ({ file, findings: fileFindings(findings, file.id) }))
    .filter((row) => passes(row, kind))
    .sort((a, b) => b.findings.length - a.findings.length || a.file.name.localeCompare(b.file.name));
}

/** The user's own files that the active tool ignores, by name. */
export const ignoredUserFiles = (report: InstructionsReport): InstructionFile[] =>
  report.files
    .filter((file) => file.repoId === '' && isIgnored(report, file))
    .sort((a, b) => a.name.localeCompare(b.name));

/** A repository's files, in the order it lists them. */
export function filesOf(report: InstructionsReport, repo: InstructionRepo): InstructionFile[] {
  const byId = new Map(report.files.map((file) => [file.id, file]));
  return repo.fileIds.map((id) => byId.get(id)).filter((file) => file !== undefined);
}

/** The repositories, the most findings first and then the most used. */
export function repoRows(report: InstructionsReport, repos: RepoNames, kind: InstructionFindingKind | null): RepoRow[] {
  const findings = ofKind(report.findings, kind);
  return report.repos
    .map((repo) => ({
      repo,
      name: repoName(repos, repo.repoId),
      files: filesOf(report, repo),
      findings: repoFindings(findings, repo),
    }))
    .filter((row) => passes(row, kind))
    .sort(
      (a, b) =>
        b.findings.length - a.findings.length || b.repo.sessions30d - a.repo.sessions30d || a.name.localeCompare(b.name),
    );
}

/**
 * The tools that are set up here but have no user-level instruction file; where
 * both are, only the active one counts.
 */
export function toolsWithoutUserFiles(report: InstructionsReport): InstructionTool[] {
  const { homes, files, activeTool } = report;
  const listed = hasBothTools(report) ? [activeTool] : (Object.keys(TOOL_LABELS) as InstructionTool[]);
  return listed.filter((tool) => homes[tool].found && !files.some((file) => file.repoId === '' && file.tools.includes(tool)));
}

/** How many repositories with no instruction file are listed one by one. */
export const BARE_REPOS_LISTED = 2;

/** A repository with no instruction file and nothing else wrong with it. */
const isBare = ({ files, findings }: RepoRow) => files.length === 0 && findings.every((finding) => finding.kind === 'missing');

/**
 * Splits off the repositories with no instruction file beyond the first ones,
 * which one row stands for. The selected one stays listed, and a row that would
 * stand for one repository is not worth it.
 */
export function splitBareRepos(rows: ReadonlyArray<RepoRow>, selected: string | null) {
  const hidden = rows.filter(isBare).slice(BARE_REPOS_LISTED).filter((row) => row.repo.repoId !== selected);
  if (hidden.length < 2) return { listed: [...rows], hidden: [] };
  return { listed: rows.filter((row) => !hidden.includes(row)), hidden };
}

/**
 * The row the page shows: the chosen one while the tables show it, else the one
 * with the most findings. With no row shown, the chosen one stays. The ignored
 * files are rows only while their section is open and no kind is chosen.
 */
export function shownSelection(
  report: InstructionsReport,
  repos: RepoNames,
  kind: InstructionFindingKind | null,
  chosen: string | null,
  ignoredOpen = false,
): string | null {
  const rows = [
    ...userFileRows(report, kind).map(({ file, findings }) => ({ id: file.id, count: findings.length })),
    ...repoRows(report, repos, kind).map(({ repo, findings }) => ({ id: repo.repoId, count: findings.length })),
    ...(ignoredOpen && kind === null ? ignoredUserFiles(report).map(({ id }) => ({ id, count: 0 })) : []),
  ];
  if (rows.some((row) => row.id === chosen)) return chosen;
  const [first] = [...rows].sort((a, b) => b.count - a.count);
  return first?.id ?? chosen;
}
