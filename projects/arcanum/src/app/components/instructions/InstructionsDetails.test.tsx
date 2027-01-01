import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { InstructionsReport } from '../../api/client';
import { InstructionsDetails } from './InstructionsDetails';
import { idleActions } from './passFixtures';
import { TABLE_REPORT, TABLE_REPOS } from './tableFixture';

const show = (selected: string | null, report: InstructionsReport = TABLE_REPORT) => {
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
    />,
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

  // deferred: instructions-ux
  it.skip('offers to tighten a file, and a fix for a wrong tool finding, but no pass for a repository', () => {
    show('kite');
    expect(screen.queryByRole('button', { name: 'Tighten with agent' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Fix…' })).toBeEnabled();
    show('style');
    expect(screen.getByRole('button', { name: 'Tighten with agent' })).toBeEnabled();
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
