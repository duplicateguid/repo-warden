import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import type { InstructionsReport, Job } from '../../api/client';
import type { InstructionsPaneProps } from '../../views/familiars/InstructionsTab';
import { SHORTENING_REASON } from './agentAtWork';
import { InstructionsDetails } from './InstructionsDetails';
import { TIGHTEN_LABEL } from './PassActions';
import { idleActions, passFixture, passState } from './passFixtures';
import { TABLE_REPORT, TABLE_REPOS } from './tableFixture';

const show = (selected: string | null, report: InstructionsReport = TABLE_REPORT, fields: Partial<InstructionsPaneProps> = {}) => {
  const onOpenFile = vi.fn();
  render(
    <InstructionsDetails
      report={report}
      repos={TABLE_REPOS}
      selected={selected}
      onOpenFile={onOpenFile}
      ignoredOpen={false}
      onToggleIgnored={vi.fn()}
      actions={idleActions()}
      className="pane"
      {...fields}
    />,
    { wrapper: MemoryRouter },
  );
  return onOpenFile;
};
const pane = () => screen.getByRole('complementary', { name: 'Instruction details' });
const section = (name: string) => screen.getByRole('region', { name });

describe('InstructionsDetails', () => {
  it('shows what a session in a repository starts with, its files and findings', () => {
    const onOpenFile = show('kite');
    expect(pane()).toHaveClass('pane');
    expect(pane()).toHaveTextContent('1 Claude session in 30 days');
    expect(section('A session here starts with')).toHaveTextContent('Claudeabout 2,000 tokens');
    expect(section('A session here starts with')).not.toHaveTextContent('Copilot');
    expect(section('Files')).toHaveTextContent(/For paths, about 1,000 tokens/);
    expect(section('Findings')).toHaveTextContent(/Risk.*Text of r1\..*Wrong tool.*Text of t1\./);
    fireEvent.click(within(section('Files')).getByRole('button', { name: 'go.md' }));
    expect(onOpenFile).toHaveBeenCalledWith('kite-go');
  });

  it('shows no Claude start or sessions where only Copilot is set up', () => {
    show('kite', {
      ...TABLE_REPORT,
      activeTool: 'copilot',
      homes: { claude: { found: false, dir: 'a' }, copilot: { found: true, dir: 'b' } },
    });
    expect(section('A session here starts with')).toHaveTextContent('Copilot');
    expect(section('A session here starts with')).not.toHaveTextContent('Claude');
    expect(pane()).not.toHaveTextContent('in 30 days');
  });

  it('says when a repository has no files and no findings', () => {
    show('busy');
    expect(pane()).toHaveTextContent('9 Claude sessions in 30 days');
    expect(section('Files')).toHaveTextContent('No instruction file');
    expect(section('Findings')).toHaveTextContent('No findings');
  });

  it('says when a repository was not looked through in full', () => {
    show('busy');
    expect(pane()).not.toHaveTextContent('Not looked through in full');
    const repos = TABLE_REPORT.repos.map((repo) => ({ ...repo, partial: repo.repoId === 'busy' }));
    show('busy', { ...TABLE_REPORT, repos });
    expect(screen.getAllByRole('complementary', { name: 'Instruction details' })[1]).toHaveTextContent(
      'Not looked through in full: it may have files and findings that are not listed.',
    );
  });

  it('shows a file with its facts, link target and findings, but no zero time', () => {
    const onOpenFile = show('style');
    expect(section('File')).toHaveTextContent(/Read byClaude.*LoadsImported.*Tokensabout 1,000.*Size4,000 bytes/);
    expect(section('File')).toHaveTextContent('Links to/dots/style.md');
    expect(section('File')).not.toHaveTextContent(/Modified|Repository/);
    expect(section('Findings')).toHaveTextContent('No findings');
    fireEvent.click(screen.getByRole('button', { name: 'style.md' }));
    expect(onOpenFile).toHaveBeenCalledWith('style');
  });

  it('offers to shorten each long file of a repository, beside its name, and the two fixes of a finding', () => {
    const files = TABLE_REPORT.files.map((file) => (file.id === 'kite-go' ? { ...file, tokens: 500 } : file));
    const actions = idleActions();
    show('kite', { ...TABLE_REPORT, files }, { actions });
    const [main, go] = within(section('Files')).getAllByRole('listitem');
    expect(go).toHaveTextContent('go.md');
    expect(within(go).queryByRole('button', { name: TIGHTEN_LABEL })).toBeNull();
    fireEvent.click(within(main).getByRole('button', { name: TIGHTEN_LABEL }));
    expect(actions.pass.start).toHaveBeenCalledWith('kite-main');
    expect(within(section('Findings')).getAllByRole('button').map((each) => each.textContent)).toEqual(['Move into AGENTS.md', 'Remove']);
  });

  it('offers to shorten a file the active agent ignores, once those are listed', () => {
    const files = TABLE_REPORT.files.map((file) => (file.id === 'kite-go' ? { ...file, tools: ['copilot' as const] } : file));
    const homes = { claude: { found: true, dir: 'a' }, copilot: { found: true, dir: 'b' } };
    show('kite', { ...TABLE_REPORT, files, homes }, { ignoredOpen: true });
    const ignored = within(section('Files')).getAllByRole('listitem')[1];
    expect(ignored).toHaveTextContent('go.mdCopilot: 1 path pattern');
    expect(within(ignored).getByRole('button', { name: TIGHTEN_LABEL })).toBeEnabled();
  });

  it('offers to shorten the selected file', () => {
    const actions = idleActions();
    show('style', TABLE_REPORT, { actions });
    fireEvent.click(screen.getByRole('button', { name: TIGHTEN_LABEL }));
    expect(actions.pass.start).toHaveBeenCalledWith('style');
  });

  it('starts no agent session while a file of the repository is shortened', () => {
    const actions = { ...idleActions(), pass: passState({ pass: passFixture({ fileId: 'kite-main', repoId: 'kite' }), running: true }) };
    show('kite', TABLE_REPORT, { actions });
    expect(screen.getByRole('button', { name: 'Work on these with an agent' })).toBeDisabled();
    expect(screen.getByText(SHORTENING_REASON)).toBeInTheDocument();
  });

  it('links a finding to the session that worked on it last, until another works there', () => {
    const ended: Job = { id: 'j1', kind: 'session', repoId: 'kite', label: '', state: 'done', steps: [], createdAt: new Date().toISOString() };
    const actions = { ...idleActions(), endedSessions: new Map([['kite', ended]]) };
    show('kite', TABLE_REPORT, { actions });
    expect(screen.getByRole('link', { name: 'An agent worked on this just now' })).toHaveAttribute('href', '/familiars?tab=jobs&job=j1');
    cleanup();
    show('kite', TABLE_REPORT, { actions: { ...actions, agentRepoIds: ['kite'] } });
    expect(screen.queryByRole('link')).toBeNull();
  });

  it('names a repository file, its patterns and when it changed', () => {
    show('kite-go');
    expect(section('File')).toHaveTextContent(/RepositoryKite.*For paths: \*\*\/\*\.go.*Modified/);
  });

  it.each([null, 'nothing'])('says nothing is selected for %s', (selected) => {
    show(selected);
    expect(pane()).toHaveTextContent('Nothing is selected.');
  });
});
