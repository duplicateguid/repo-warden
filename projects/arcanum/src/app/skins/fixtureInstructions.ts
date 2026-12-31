import type { InstructionFile, InstructionsReport } from '../api/client';

const userFile = (id: string, name: string, tokens: number, fields: Partial<InstructionFile> = {}): InstructionFile => ({
  id,
  tools: ['claude'],
  repoId: '',
  name,
  dir: '~/.claude',
  loads: 'always',
  patterns: [],
  bytes: tokens * 4,
  tokens,
  modifiedAt: '2026-01-02T03:04:05Z',
  linkTarget: '',
  ...fields,
});

/** A small report: two user files that start a session, one rule that does not, and two findings. */
export const FIXTURE_INSTRUCTIONS: InstructionsReport = {
  checkedAt: '2026-01-02T03:04:05Z',
  homes: {
    claude: { found: true, dir: '~/.claude' },
    copilot: { found: false, dir: '~/.copilot' },
  },
  activeTool: 'claude',
  alwaysLoadedTokens: { claude: 1234, copilot: 0 },
  weightBudgetTokens: 8000,
  userPartial: false,
  files: [
    userFile('file-main', 'CLAUDE.md', 1000),
    userFile('file-import', 'style.md', 234, { loads: 'import' }),
    userFile('file-go', 'rules/go.md', 500, { loads: 'paths', patterns: ['**/*.go'] }),
  ],
  repos: [{ repoId: 'repo-kite', fileIds: [], sessions30d: 3, tokens: { claude: 1234, copilot: 0 }, partial: false }],
  findings: [
    { id: 'finding-missing', kind: 'missing', fileId: '', repoId: 'repo-kite', text: 'This repository has no instruction file.', tool: '' },
    { id: 'finding-broken', kind: 'broken', fileId: 'file-main', repoId: '', text: 'It imports a file that is not there.', tool: '' },
  ],
};
