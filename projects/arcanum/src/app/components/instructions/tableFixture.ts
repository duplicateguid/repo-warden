/** A report with user files, repositories and findings for the table and pane tests. */
import type { InstructionFile, InstructionFinding, InstructionFindingKind, InstructionsReport } from '../../api/client';
import { FIXTURE_INSTRUCTIONS } from '../../skins/fixtureInstructions';

const [base] = FIXTURE_INSTRUCTIONS.files;

const file = (id: string, name: string, fields: Partial<InstructionFile> = {}): InstructionFile => ({ ...base, id, name, ...fields });

const finding = (id: string, kind: InstructionFindingKind, fileId: string, repoId = ''): InstructionFinding => ({
  id,
  kind,
  fileId,
  repoId,
  text: `Text of ${id}.`,
  tool: '',
});

const repo = (repoId: string, sessions30d: number, fileIds: string[] = []) => ({
  repoId,
  fileIds,
  sessions30d,
  tokens: { claude: 2000, copilot: 0 },
  partial: false,
});

export const TABLE_REPOS = [
  { id: 'kite', name: 'Kite' },
  { id: 'busy', name: 'Busy' },
  { id: 'anvil', name: 'Anvil' },
  { id: 'bare', name: 'Bare' },
];

export const TABLE_REPORT: InstructionsReport = {
  ...FIXTURE_INSTRUCTIONS,
  files: [
    file('style', 'style.md', { loads: 'import', modifiedAt: '0001-01-01T00:00:00Z', linkTarget: '/dots/style.md' }),
    file('main', 'CLAUDE.md', { tools: ['claude', 'copilot'] }),
    file('kite-main', 'CLAUDE.md', { repoId: 'kite', dir: '~/Git/kite' }),
    file('kite-go', 'go.md', { repoId: 'kite', loads: 'paths', patterns: ['**/*.go'] }),
  ],
  repos: [repo('bare', 0), repo('anvil', 0), repo('busy', 9), repo('kite', 1, ['kite-main', 'kite-go'])],
  findings: [
    finding('w1', 'weight', 'main'),
    finding('w2', 'weight', 'main'),
    finding('b1', 'broken', 'main'),
    finding('r1', 'risk', 'kite-main'),
    finding('t1', 'wrong_tool', '', 'kite'),
  ],
};
