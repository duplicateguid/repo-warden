/** Passes and proposals for the tests of the pane's actions. */
import { vi } from 'vitest';
import type { InstructionPass, InstructionProposal } from '../../api/client';
import type { AgentSession, AgentSessionControl } from './agentSession';
import type { PaneActions } from './PassActions';
import type { PassState } from './usePass';

export const passFixture = (fields: Partial<InstructionPass> = {}): InstructionPass => ({
  id: 'pass-1',
  kind: 'tighten',
  fileId: 'main',
  repoId: '',
  tool: 'claude',
  status: 'running',
  startedAt: new Date().toISOString(),
  output: ['reading CLAUDE.md'],
  error: '',
  proposalId: '',
  ...fields,
});

export const passState = (fields: Partial<PassState> = {}): PassState => ({
  pass: null,
  running: false,
  error: '',
  start: vi.fn().mockResolvedValue(undefined),
  cancel: vi.fn(),
  dismiss: vi.fn(),
  ...fields,
});

export const agentSessionFixture = (fields: Partial<AgentSession> = {}): AgentSession => ({
  key: 1,
  repoId: 'kite',
  kind: 'work',
  tool: 'claude',
  hidden: false,
  ended: false,
  ...fields,
});

export const agentControl = (session: AgentSession | null = null): AgentSessionControl => ({
  session,
  start: vi.fn(),
  end: vi.fn(),
  finished: vi.fn(),
  toggleHidden: vi.fn(),
});

/** A pane with no pass and no fix to make, and no agent terminal. */
export const idleActions = (): PaneActions => ({
  pass: passState(),
  fix: vi.fn(),
  agent: agentControl(),
  agentRepoIds: [],
  endedSessions: new Map(),
});

export const proposalFixture = (fields: Partial<InstructionProposal> = {}): InstructionProposal => ({
  id: 'prop-1',
  status: 'open',
  createdAt: new Date().toISOString(),
  changedAt: new Date().toISOString(),
  findingId: 'f1',
  fileId: 'main',
  repoId: '',
  realRepoId: '',
  reason: 'Shorter.',
  pass: 'tighten',
  tool: 'claude',
  files: [{ path: '~/.claude/CLAUDE.md', action: 'change' }],
  undoable: false,
  ...fields,
});
