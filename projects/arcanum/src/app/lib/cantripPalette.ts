import type { Cantrip } from '../api/client';

export const DEFAULT_GROUP = 'General';
export const FALLBACK_REASON = 'Not available for this repository';
export const FLEET_GROUP = 'Fleet';
export const ALL_REPOSITORIES = 'All repositories';

const SCOPE_FLEET = 'all';
const TRIGGER_MANUAL = 'manual';

/** One cantrip as the palette lists it. */
export interface PaletteEntry {
  name: string;
  cantrip: Cantrip;
  label: string;
  group: string;
}

/** A cantrip the palette holds back, with what to tell the user about it. */
export interface HiddenEntry extends PaletteEntry {
  reason: string;
}

export interface PalettePartition {
  runnable: PaletteEntry[];
  hidden: HiddenEntry[];
}

export function ecosystemReason(ecosystem: string): string {
  return `Not a ${ecosystem} repository`;
}

function isManual(cantrip: Cantrip): boolean {
  return !cantrip.trigger || cantrip.trigger === TRIGGER_MANUAL;
}

/** Fleet cantrips run on every repo at once, and auto or badge ones are never launched by hand. */
function isPerRepoManual(cantrip: Cantrip): boolean {
  return cantrip.scope !== SCOPE_FLEET && isManual(cantrip);
}

function toEntry(name: string, cantrip: Cantrip): PaletteEntry {
  return { name, cantrip, label: cantrip.description || name, group: cantrip.group || DEFAULT_GROUP };
}

function matchesEcosystem(cantrip: Cantrip, ecosystems: ReadonlySet<string>): boolean {
  return !cantrip.ecosystem || ecosystems.has(cantrip.ecosystem);
}

/**
 * Split the cantrips a person could launch on one repo into those that can
 * run and those that cannot. A cantrip is held back when the repo is not of
 * its ecosystem, or when the daemon reported that its condition failed. An
 * availability map with no entry for a cantrip means "not known to fail".
 */
export function partitionCantrips(
  cantrips: Record<string, Cantrip>,
  ecosystems: readonly string[] | undefined,
  availability: Readonly<Record<string, boolean>>,
): PalettePartition {
  const ecoSet = new Set(ecosystems ?? []);
  const partition: PalettePartition = { runnable: [], hidden: [] };
  for (const [name, cantrip] of Object.entries(cantrips)) {
    if (!isPerRepoManual(cantrip)) continue;
    const entry = toEntry(name, cantrip);
    if (!matchesEcosystem(cantrip, ecoSet)) {
      partition.hidden.push({ ...entry, reason: ecosystemReason(cantrip.ecosystem ?? '') });
    } else if (availability[name] === false) {
      partition.hidden.push({ ...entry, reason: cantrip.reason || FALLBACK_REASON });
    } else {
      partition.runnable.push(entry);
    }
  }
  return partition;
}

/** Whether any cantrip that could show for this repo has a condition the daemon must evaluate. */
export function needsProbe(cantrips: Record<string, Cantrip>, ecosystems: readonly string[] | undefined): boolean {
  const ecoSet = new Set(ecosystems ?? []);
  return Object.values(cantrips).some(
    (c) => isPerRepoManual(c) && matchesEcosystem(c, ecoSet) && Boolean(c.condition),
  );
}

export function filterEntries<T extends PaletteEntry>(entries: readonly T[], query: string): T[] {
  const needle = query.trim().toLowerCase();
  if (!needle) return [...entries];
  return entries.filter((e) =>
    [e.label, e.name, e.group].some((text) => text.toLowerCase().includes(needle)),
  );
}

/** Group entries by their group name, keeping first-seen order. */
export function groupEntries<T extends PaletteEntry>(entries: readonly T[]): Array<[string, T[]]> {
  const groups = new Map<string, T[]>();
  for (const entry of entries) {
    const list = groups.get(entry.group) ?? [];
    list.push(entry);
    groups.set(entry.group, list);
  }
  return Array.from(groups.entries());
}

const SHELL_SAFE_WORD = /^[A-Za-z0-9_@+:,./-]+$/;
const SHELL_QUOTE_OR_BACKSLASH = /['\\]/g;

/**
 * Quote a value as one literal shell word. Values made only of safe characters
 * are returned unchanged. Keep it in step with shellQuote in
 * internal/cantrip/template.go.
 *
 * Fish treats a backslash as an escape inside single quotes, so backslashes go
 * outside them.
 */
export function shellQuote(value: string): string {
  if (SHELL_SAFE_WORD.test(value)) return value;
  return `'${value.replace(SHELL_QUOTE_OR_BACKSLASH, (char) => `'\\${char}'`)}'`;
}

// The quoted values are only read literally where the shell is reading plain
// code. The scanner below finds the placeholders that sit anywhere else. Keep
// it in step with internal/cantrip/quoting.go; both run
// internal/cantrip/testdata/placeholder_cases.json.

type ShellFrame = 'code' | 'paren' | 'param' | 'single' | 'ansi' | 'double' | 'backtick';

interface Scanner {
  template: string;
  pos: number;
  stack: ShellFrame[];
  hereDoc: boolean;
}

type Reason = (placeholder: string) => string;

const quotedReason: Reason = (p) => `${p} is inside quotes; write it outside them, for example echo "== "${p}" =="`;
const backtickReason: Reason = (p) => `${p} is inside backticks; use $(…) instead`;
const paramReason: Reason = (p) => `${p} is inside \${…}; write it outside the braces`;
const hereDocReason: Reason = (p) => `${p} follows a here-document (<<), where quoting does not protect it`;
const backslashReason: Reason = (p) => `${p} follows a backslash; remove the backslash`;

const PATH_VARIABLE = '{repo}';
const NAME_VARIABLE = '{repo.name}';
const BRANCH_VARIABLE = '{repo.branch}';
const REPO_VARIABLES = [PATH_VARIABLE, NAME_VARIABLE, BRANCH_VARIABLE];
const ESCAPE = '\\';
/** The characters after which `#` starts a comment. */
const WORD_BREAKS = ' \t\n;&|()<>';
const HERE_STRING = '<<<';
const HERE_DOC = '<<';
const CLOSERS: Readonly<Record<string, ShellFrame>> = { ')': 'paren', '}': 'param', '`': 'backtick' };
const QUOTE_OPENERS: ReadonlyArray<[string, ShellFrame]> = [
  [`$'`, 'ansi'],
  [`'`, 'single'],
  ['"', 'double'],
  ['(', 'paren'],
  ['`', 'backtick'],
];

function placeholderAt(template: string, pos: number): string | undefined {
  return REPO_VARIABLES.find((variable) => template.startsWith(variable, pos));
}

function topFrame(s: Scanner): ShellFrame {
  return s.stack[s.stack.length - 1];
}

function push(s: Scanner, frame: ShellFrame, width: number): void {
  s.stack.push(frame);
  s.pos += width;
}

function pop(s: Scanner): void {
  s.stack.pop();
  s.pos += 1;
}

/** Why the current position cannot hold a placeholder, if it cannot. */
function contextReason(s: Scanner): Reason | undefined {
  // Backticks strip backslashes from everything inside them, however deep.
  if (s.stack.includes('backtick')) return backtickReason;
  const frame = topFrame(s);
  if (frame === 'single' || frame === 'ansi' || frame === 'double') return quotedReason;
  if (frame === 'param') return paramReason;
  return s.hereDoc ? hereDocReason : undefined;
}

/** Reads text in which only the closing quote, and perhaps a backslash, is special. */
function stepQuoted(s: Scanner, closing: string, escapable: boolean): void {
  const char = s.template[s.pos];
  if (escapable && char === ESCAPE) s.pos += 2;
  else if (char === closing) pop(s);
  else s.pos += 1;
}

/** Enters `$(` or `${` at the current position. */
function openExpansion(s: Scanner): boolean {
  if (s.template.startsWith('$$', s.pos)) s.pos += 2;
  else if (s.template.startsWith('$(', s.pos)) push(s, 'paren', 2);
  // `${repo}` holds a placeholder, not the start of a parameter expansion.
  else if (s.template.startsWith('${', s.pos) && !placeholderAt(s.template, s.pos + 1)) push(s, 'param', 2);
  else return false;
  return true;
}

function stepDouble(s: Scanner): void {
  if (s.template[s.pos] === '`') push(s, 'backtick', 1);
  else if (!openExpansion(s)) stepQuoted(s, '"', true);
}

function openQuote(s: Scanner): boolean {
  const opener = QUOTE_OPENERS.find(([text]) => s.template.startsWith(text, s.pos));
  if (!opener || (opener[1] === 'backtick' && topFrame(s) === 'backtick')) return false;
  push(s, opener[1], opener[0].length);
  return true;
}

function closeFrame(s: Scanner): boolean {
  if (CLOSERS[s.template[s.pos]] !== topFrame(s)) return false;
  pop(s);
  return true;
}

function skipComment(s: Scanner): boolean {
  if (s.template[s.pos] !== '#' || (s.pos > 0 && !WORD_BREAKS.includes(s.template[s.pos - 1]))) return false;
  const end = s.template.indexOf('\n', s.pos);
  s.pos = end < 0 ? s.template.length : end;
  return true;
}

function readRedirect(s: Scanner): boolean {
  if (s.template.startsWith(HERE_STRING, s.pos)) {
    s.pos += HERE_STRING.length;
  } else if (s.template.startsWith(HERE_DOC, s.pos)) {
    s.hereDoc = true;
    s.pos += HERE_DOC.length;
  } else {
    return false;
  }
  return true;
}

/** Reads unquoted shell text. */
function stepCode(s: Scanner): void {
  if (openQuote(s) || openExpansion(s) || closeFrame(s) || skipComment(s) || readRedirect(s)) return;
  s.pos += s.template[s.pos] === ESCAPE ? 2 : 1;
}

function step(s: Scanner): void {
  const frame = topFrame(s);
  if (frame === 'single') stepQuoted(s, `'`, false);
  else if (frame === 'ansi') stepQuoted(s, `'`, true);
  else if (frame === 'double') stepDouble(s);
  else stepCode(s);
}

/** Consumes the next token, returning why it is refused if it is. */
function nextToken(s: Scanner): string | undefined {
  const placeholder = placeholderAt(s.template, s.pos);
  if (placeholder) {
    s.pos += placeholder.length;
    return contextReason(s)?.(placeholder);
  }
  const escaped = s.template[s.pos] === ESCAPE ? placeholderAt(s.template, s.pos + 1) : undefined;
  if (escaped) return (contextReason(s) ?? backslashReason)(escaped);
  step(s);
  return undefined;
}

/**
 * Why a repository placeholder in the template would not be read as one literal
 * word, or null when every placeholder is safe.
 */
export function placeholderProblem(template: string): string | null {
  const scanner: Scanner = { template, pos: 0, stack: ['code'], hereDoc: false };
  while (scanner.pos < template.length) {
    const problem = nextToken(scanner);
    if (problem) return problem;
  }
  return null;
}

const REPO_VARIABLE = /\{repo(?:\.name|\.branch)?\}/g;
/** Control characters and the Unicode line separators. */
const CONTROL_CHARACTER = /[\p{Cc}\u2028\u2029]/u;
/** The terminal drops what does not fit in its line buffer, newline included. */
const MAX_LINE_BYTES = 4096;

function assertTypeable(command: string): void {
  const encoder = new TextEncoder();
  if (command.split('\n').some((line) => encoder.encode(line).length >= MAX_LINE_BYTES)) {
    throw new Error(`a line of the command is ${MAX_LINE_BYTES} bytes or longer, more than a terminal accepts`);
  }
}

/**
 * Expand the template variables a terminal run understands. The values are
 * already shell-quoted, so a cantrip must write them outside its own quotes:
 * `echo "== "{repo.name}" =="`, never `echo "== {repo.name} =="`.
 *
 * Throws, so that nothing is typed, when a placeholder is inside quotes, a
 * substituted value holds a control character, or a line is too long for the
 * terminal. The result is typed into the user's own shell, where a control
 * character is a key press.
 *
 * All variables are replaced in one pass, so a path that contains the text of
 * a variable is not expanded again. The branch is read by the shell when the
 * command runs, because it may have changed since the dashboard last scanned.
 */
export function expandForTerminal(run: string, repoPath: string): string {
  const problem = placeholderProblem(run);
  if (problem) throw new Error(problem);

  const path = shellQuote(repoPath);
  const values: Record<string, string> = {
    [PATH_VARIABLE]: path,
    [NAME_VARIABLE]: shellQuote(repoPath.split('/').pop() || repoPath),
    [BRANCH_VARIABLE]: `"$(git -C ${path} branch --show-current)"`,
  };
  const command = run.replace(REPO_VARIABLE, (variable) => {
    // The name and the branch source are both taken from the path.
    if (CONTROL_CHARACTER.test(repoPath)) throw new Error('the repository path contains a control character');
    return values[variable];
  });
  assertTypeable(command);
  return command;
}

/** The cantrips that run across every repository at once. */
export function fleetEntries(cantrips: Record<string, Cantrip>): PaletteEntry[] {
  return Object.entries(cantrips)
    .filter(([, cantrip]) => cantrip.scope === SCOPE_FLEET && isManual(cantrip))
    .map(([name, cantrip]) => ({ ...toEntry(name, cantrip), group: cantrip.group || FLEET_GROUP }));
}

/** A repository the palette can be pointed at. */
export interface PaletteTarget {
  id: string;
  name: string;
}

/** The repositories whose name contains the query, in their given order. */
export function filterTargets<T extends PaletteTarget>(targets: readonly T[], query: string): T[] {
  const needle = query.trim().toLowerCase();
  if (!needle) return [...targets];
  return targets.filter((target) => target.name.toLowerCase().includes(needle));
}

const REPO_ROUTE = 'repo';

/** The repository a `/repo/:id` route is showing, if the path is one. */
export function repoIdFromPath(pathname: string): string | null {
  const [first, id] = pathname.split('/').filter(Boolean);
  return first === REPO_ROUTE && id ? decodeURIComponent(id) : null;
}

/** The terminal command for a fleet run the dashboard has already confirmed. */
export function fleetRunCommand(name: string, confirmed?: boolean): string {
  // The CLI prompts for cantrips marked confirm; the UI has asked already.
  return `arc cantrip run ${name}${confirmed ? ' --yes' : ''}`;
}
