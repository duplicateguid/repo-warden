import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import {
  CLEAN_UP_SAYS,
  cleanUpSentence,
  DETAILS_LABEL,
  FamiliarDetails,
  NOT_AVAILABLE,
  removeBlocker,
  upstreamText,
  type StartedBy,
} from './FamiliarDetails';
import { spyActions } from './listPropsFixture';

const openInEditor = vi.hoisted(() => vi.fn().mockResolvedValue({ editor: 'code' }));
vi.mock('../../views/familiars/useFamiliarActions', async (original) => ({
  ...(await original<typeof import('../../views/familiars/useFamiliarActions')>()),
  openInEditor,
}));

const NOW = Date.parse('2026-01-12T12:00:00Z');
const { rows, unattached } = FIXTURE_FAMILIARS;
const [waiting, onMain, , atRisk, parked, landed] = rows;
const loose = unattached[0];

function show(row: Familiar, startedBy?: StartedBy) {
  const actions = spyActions();
  render(<FamiliarDetails row={row} actions={actions} startedBy={startedBy} now={() => NOW} />);
  return { actions, pane: screen.getByRole('complementary', { name: DETAILS_LABEL }) };
}

const sections = () => screen.queryAllByRole('region').map((section) => section.getAttribute('aria-label'));

/** A section's labels and values. */
function facts(title: string): Record<string, string | null> {
  const section = screen.getByRole('region', { name: title });
  const values = within(section).getAllByRole('definition');
  return Object.fromEntries(within(section).getAllByRole('term').map((term, at) => [term.textContent, values[at].textContent]));
}

const button = (label: string) => screen.getByRole('button', { name: new RegExp(`^${label}:`) });

describe('FamiliarDetails', () => {
  it('names the row, its state and time in it, and the repository', () => {
    const { pane } = show(waiting);
    expect(within(pane).getByRole('heading', { level: 2 })).toHaveTextContent('Choose a default theme');
    expect(pane.querySelector('header')).toHaveTextContent('Needs you for 3 minlantern-service');
    expect(pane.querySelector('.arc-state-motion')).toHaveAttribute('data-state', 'needs-you');
  });

  it.each([
    { what: 'a waiting session with a pull request', row: waiting, want: ['Session', 'Worktree', 'Pull request', 'Clean-up'] },
    { what: 'a main checkout', row: onMain, want: ['Session', 'Worktree'] },
    { what: 'a worktree without a session', row: parked, want: ['Worktree', 'Clean-up'] },
    { what: 'an unattached session', row: loose, want: ['Session'] },
    { what: 'a row with nothing known', row: { id: 'x', state: 'parked', origin: 'user' } as Familiar, want: [] },
  ])('has the sections $want for $what', ({ row, want }) => {
    show(row);
    expect(sections()).toEqual(want);
  });

  it('says where the session runs, what it waits for, who started it and when', () => {
    const onShow = vi.fn();
    show(waiting, { name: 'Plan the work', onShow });
    expect(facts('Session')).toEqual({
      'Runs in': 'Claude desktop app',
      'Waiting for': 'permission to run a command, for 3 min',
      'Started by': 'Plan the work',
      Started: '4 h ago',
    });
    const parent = screen.getByRole('button', { name: 'Plan the work' });
    // A button takes the theme's base size unless it is given the pane's own.
    expect(parent).toHaveClass('text-xs', 'font-normal');
    fireEvent.click(parent);
    expect(onShow).toHaveBeenCalled();
  });

  it('names a parent that is not shown, and leaves out what is unknown', () => {
    const zero = '0001-01-01T00:00:00Z';
    show({ ...onMain, stateSince: zero, session: { ...onMain.session!, startedAt: zero } }, { name: 'Ended' });
    expect(facts('Session')).toEqual({ 'Runs in': 'A terminal', 'Started by': 'Ended' });
    expect(screen.queryByRole('button', { name: 'Ended' })).toBeNull();
    expect(screen.getByRole('complementary').querySelector('header')).toHaveTextContent(/Active(?! for)/);
  });

  it('describes the worktree, its path cut from the start', () => {
    show(atRisk);
    expect(facts('Worktree')).toEqual({
      Branch: 'spike/offline-cache',
      Path: atRisk.worktree!.path,
      Upstream: '3 ahead, 14 behind',
      Uncommitted: '3 files',
      'Last commit': 'wip: try an offline cache, 11 d ago',
    });
    const path = within(screen.getByRole('region', { name: 'Worktree' })).getByText(atRisk.worktree!.path);
    expect(path.tagName).toBe('BDI');
    expect(path.parentElement).toHaveClass('[direction:rtl]', 'truncate');
  });

  it('says the main checkout is one, and leaves out an unknown last commit', () => {
    show({ ...onMain, worktree: { ...onMain.worktree!, lastCommit: undefined } });
    expect(facts('Worktree')).toMatchObject({ Branch: 'main (main checkout)', Uncommitted: 'Nothing' });
    expect(facts('Worktree')).not.toHaveProperty('Last commit');
  });

  it.each([
    {
      pr: waiting.pr!,
      want: { Number: '#12', Title: 'Add a theme picker', Checks: 'Passing', Review: 'Review required' },
    },
    { pr: { ...waiting.pr!, isDraft: true, title: undefined, checks: 'fail', review: undefined }, want: { Number: '#12 (draft)', Checks: 'Failing' } },
    { pr: { ...waiting.pr!, state: 'MERGED', checks: 'odd', review: 'ODD' }, want: { Number: '#12 (merged)', Title: 'Add a theme picker', Checks: 'odd', Review: 'ODD' } },
  ])('describes the pull request as $want', ({ pr, want }) => {
    show({ ...waiting, pr });
    expect(facts('Pull request')).toEqual(want);
    expect(within(screen.getByRole('region', { name: 'Pull request' })).getByRole('link')).toHaveAttribute('href', pr.url);
  });

  it('offers every action of a worktree without a session, and says why Open is not one', () => {
    const { actions } = show(parked);
    expect(button('Open')).toBeDisabled();
    expect(button('Open')).toHaveAttribute('title', NOT_AVAILABLE.open);
    fireEvent.click(button('Open terminal'));
    fireEvent.click(button('Open in editor'));
    expect(openInEditor).toHaveBeenCalledWith(parked.repoId, parked.worktree);
    fireEvent.click(button('Copy path'));
    fireEvent.click(button('Remove'));
    expect(actions.onOpenTerminal).toHaveBeenCalledWith(parked);
    expect(actions.onCopyPath).toHaveBeenCalledWith(parked);
    expect(actions.onRemove).toHaveBeenCalledWith(parked);
  });

  it('opens a terminal session, and will not remove the worktree it is in', () => {
    const { actions } = show(onMain);
    fireEvent.click(button('Open'));
    expect(actions.onOpenSession).toHaveBeenCalledWith(onMain);
    expect(button('Remove')).toBeDisabled();
    expect(button('Remove')).toHaveAttribute('title', NOT_AVAILABLE.removeLive);
  });

  it('links a desktop session, and has no terminal for an unattached one', () => {
    show(waiting);
    expect(screen.getByRole('link', { name: 'Open: Choose a default theme' })).toHaveAttribute('title', 'Open in the Claude app');
  });

  it('disables what an unattached session has no worktree for', () => {
    show(loose);
    expect(button('Open terminal')).toHaveAttribute('title', NOT_AVAILABLE.terminal);
    expect(button('Open terminal')).toBeDisabled();
    expect(button('Open in editor')).toBeDisabled();
    expect(button('Open in editor')).toHaveAttribute('title', NOT_AVAILABLE.terminal);
    expect(button('Copy path')).toBeEnabled();
    expect(button('Remove')).toBeDisabled();
  });

  it('disables Copy path where no directory is known', () => {
    show({ id: 'x', state: 'parked', origin: 'user' });
    expect(button('Copy path')).toBeDisabled();
    expect(button('Copy path')).toHaveAttribute('title', NOT_AVAILABLE.copy);
  });

  it('draws a path or a title as text, never as markup', () => {
    const markup = '<img src=x onerror=alert(1)>';
    const { pane } = show({ ...waiting, pr: { ...waiting.pr!, title: markup } });
    expect(facts('Pull request').Title).toBe(markup);
    expect(pane.querySelector('img')).toBeNull();
  });
});

describe('removeBlocker', () => {
  it.each([
    { row: parked, want: undefined },
    { row: waiting, want: NOT_AVAILABLE.removeLive },
    { row: loose, want: NOT_AVAILABLE.removeLive },
    { row: { ...parked, worktree: undefined }, want: NOT_AVAILABLE.removeNone },
    { row: { ...parked, worktree: { ...parked.worktree!, isMain: true } }, want: NOT_AVAILABLE.removeMain },
  ])('says $want', ({ row, want }) => {
    expect(removeBlocker(row)).toBe(want);
  });
});

describe('cleanUpSentence', () => {
  it.each([
    { row: landed, want: CLEAN_UP_SAYS.removes },
    { row: { ...parked, nothingToLose: true }, want: CLEAN_UP_SAYS.whenParked },
    { row: { ...landed, cleanup: { wouldRemove: false, keptReason: 'it is locked' } }, want: 'Kept: it is locked.' },
    { row: { ...landed, cleanup: { wouldRemove: false } }, want: 'Kept.' },
    { row: loose, want: undefined },
  ])('says $want', ({ row, want }) => {
    expect(cleanUpSentence(row)).toBe(want);
  });
});

describe('upstreamText', () => {
  const wt = parked.worktree!;

  it.each([
    { over: { remoteGone: true }, want: 'Upstream branch deleted' },
    { over: { hasUpstream: false }, want: 'No upstream' },
    { over: { hasUpstream: true, ahead: 0, behind: 0 }, want: 'Up to date' },
    { over: { hasUpstream: true, ahead: 2, behind: 1 }, want: '2 ahead, 1 behind' },
  ])('says $want', ({ over, want }) => {
    expect(upstreamText({ ...wt, ...over })).toBe(want);
  });
});
