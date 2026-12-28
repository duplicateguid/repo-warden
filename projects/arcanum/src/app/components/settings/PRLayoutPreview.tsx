import type { PRDisplayFields, PRLayout, SearchPRInfo } from '../../api/client';
import { PRGroup } from '../pr/PRRows';
import { SEARCH_SKIP } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';

export const PR_LAYOUT_OPTIONS: { value: PRLayout; label: string; description: string }[] = [
  { value: 'current', label: 'Current', description: "Today's layout — all metadata in one compact pill." },
  { value: 'a', label: 'Refined List', description: 'Same density, fixed hierarchy. A labeled CI pill leads each metadata row.' },
  { value: 'b', label: 'Cards', description: 'Each PR is a card with a CI-colored accent and breathing room. Lower density.' },
  { value: 'c', label: 'Status Grid', description: 'Aligned columns so a whole column of CI statuses can be scanned at a glance.' },
];

const PREVIEW_REPO = 'arcanum/observatory';
const PREVIEW_PR_BASE: Pick<SearchPRInfo, 'state' | 'url' | 'baseBranch' | 'repoFullName' | 'labels' | 'role' | 'isTracked'> = {
  state: 'OPEN',
  url: '',
  baseBranch: 'main',
  repoFullName: PREVIEW_REPO,
  labels: [],
  role: 'reviewer',
  isTracked: true,
};

/** Sample pull requests covering every state a display field can show. */
export const PREVIEW_PRS: SearchPRInfo[] = [
  {
    ...PREVIEW_PR_BASE,
    number: 42,
    title: 'feat: chart the constellation of tracked repositories',
    reviewDecision: 'APPROVED',
    checkStatus: 'pass',
    headBranch: 'feat/constellation',
    isDraft: false,
    createdAt: new Date(Date.now() - 3 * 24 * 60 * 60 * 1000).toISOString(),
    additions: 42,
    deletions: 18,
    author: 'astrolabe',
    bodySnippet: 'Plots every tracked repository by last activity, so stale ones drift to the edge of the chart.',
  },
  {
    ...PREVIEW_PR_BASE,
    number: 41,
    title: 'fix: keep the sync queue from stalling on a locked index',
    reviewDecision: 'CHANGES_REQUESTED',
    checkStatus: 'fail',
    headBranch: 'fix/sync-queue',
    isDraft: true,
    createdAt: new Date(Date.now() - 5 * 60 * 60 * 1000).toISOString(),
    additions: 7,
    deletions: 3,
    author: 'quill',
    bodySnippet: 'Retries the fetch once the index lock clears instead of dropping the repository from the queue.',
  },
  {
    ...PREVIEW_PR_BASE,
    number: 40,
    title: 'chore(deps): bump golang.org/x/sync from 0.18.0 to 0.19.0',
    reviewDecision: 'REVIEW_REQUIRED',
    checkStatus: 'pending',
    headBranch: 'dependabot/go_modules/golang.org/x/sync-0.19.0',
    isDraft: false,
    createdAt: new Date(Date.now() - 40 * 60 * 1000).toISOString(),
    additions: 2,
    deletions: 2,
    author: 'dependabot[bot]',
    bodySnippet: 'Bumps golang.org/x/sync from 0.18.0 to 0.19.0.',
  },
];

const noop = () => {};
const neverSelected = () => false;

/**
 * Live preview of the Pull Requests list: sample pull requests drawn by the
 * same row components the destination uses, in the chosen layout, with the
 * chosen display fields and description snippets. Inert, so the sample rows
 * cannot be selected or followed.
 */
export function PRLayoutPreview({ layout, fields, expanded }: Readonly<{ layout: PRLayout; fields: PRDisplayFields; expanded: boolean }>) {
  return (
    <figure {...SEARCH_SKIP} className="m-0 space-y-1.5">
      <figcaption className="text-[10px] uppercase tracking-wider text-[var(--arc-text-tertiary)]">Preview</figcaption>
      <Surface
        as="div"
        inert
        data-testid="pr-layout-preview"
        data-layout={layout}
        className="rounded-lg overflow-hidden p-0 bg-[var(--arc-bg-deep)]/40 border-[var(--arc-border)]/50"
      >
        <PRGroup
          repoName={PREVIEW_REPO}
          prs={PREVIEW_PRS}
          layout={layout}
          displayFields={fields}
          expandedView={expanded}
          isSelected={neverSelected}
          onToggle={noop}
        />
      </Surface>
    </figure>
  );
}
