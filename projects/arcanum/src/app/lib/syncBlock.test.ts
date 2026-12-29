import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SyncBlock, SyncBlockReason } from '../api/client';
import { FIXTURE_REPO } from '../skins/fixtureRepo';
import { firstFiles, syncBlockAction, syncBlockSummary, syncBlockText } from './syncBlock';

function block(overrides: Partial<SyncBlock> = {}): SyncBlock {
  return { reason: 'uncommitted', branch: 'main', detail: 'd', files: ['a.ts', 'b.ts'], fileCount: 2, since: '2026-01-01T10:00:00Z', ...overrides };
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime('2026-01-01T12:00:00Z');
});
afterEach(() => { vi.useRealTimers(); });

describe('syncBlockText', () => {
  it('has nothing to say about a repository that can be synced', () => {
    expect(syncBlockText(FIXTURE_REPO)).toBeUndefined();
  });

  it.each<[SyncBlockReason, number, string, string]>([
    ['uncommitted', 1, '1 uncommitted change', 'Commit or discard, then sync'],
    ['uncommitted', 5, '5 uncommitted changes', 'Commit or discard, then sync'],
    ['in-the-way', 1, '1 file in the way', 'Move or delete, then sync'],
    ['hidden', 2, '2 files hidden from git', 'Unhide, then sync'],
    ['partial', 3, '3 files half-updated', 'Restore the files, then sync'],
  ])('%s with %i files', (reason, fileCount, headline, action) => {
    const repo = { ...FIXTURE_REPO, uncommittedChanges: 1, syncBlocked: block({ reason, fileCount }) };
    expect(syncBlockText(repo)).toMatchObject({ headline, action, gone: false });
    expect(syncBlockAction(repo.syncBlocked)).toBe(action);
  });

  it.each<[SyncBlockReason, 'clean' | 'unreadable' | 'missing', boolean]>([
    ['uncommitted', 'clean', true],
    ['partial', 'clean', true],
    ['in-the-way', 'clean', false],
    ['hidden', 'clean', false],
    ['uncommitted', 'unreadable', false],
    ['uncommitted', 'missing', false],
  ])('%s without uncommitted changes in a %s repository: gone is %s', (reason, status, gone) => {
    const text = syncBlockText({ ...FIXTURE_REPO, status, syncBlocked: block({ reason }) });
    expect(text?.gone).toBe(gone);
    expect(text?.headline === 'The changes are gone').toBe(gone);
    expect(text?.action === 'Sync to clear this').toBe(gone);
  });

  it.each<[string, Partial<SyncBlock>, string]>([
    ['on the same branch', {}, 'Blocked 2h ago'],
    ['on another branch', { branch: 'feat/x' }, 'Blocked 2h ago on feat/x'],
    ['without a branch', { branch: '' }, 'Blocked 2h ago'],
    ['at an unreadable time', { since: '' }, 'Blocked'],
  ])('says since when, %s', (_name, overrides, since) => {
    expect(syncBlockText({ ...FIXTURE_REPO, syncBlocked: block(overrides) })?.since).toBe(since);
  });
});

describe('the files', () => {
  it('counts those that are not shown, also those the server left out', () => {
    expect(firstFiles(block({ files: ['a', 'b', 'c'], fileCount: 40 }), 2)).toEqual({ shown: ['a', 'b'], more: 38 });
    expect(firstFiles(block(), 2)).toEqual({ shown: ['a.ts', 'b.ts'], more: 0 });
  });

  it.each<[string, Partial<SyncBlock>, string]>([
    ['all of a few', {}, '2 uncommitted changes: a.ts, b.ts'],
    ['the first of many', { files: ['a', 'b', 'c', 'd'], fileCount: 12 }, '12 uncommitted changes: a, b, c and 9 more'],
    ['none when none are known', { files: [], fileCount: 3 }, '3 uncommitted changes'],
  ])('names %s in one line', (_name, overrides, summary) => {
    expect(syncBlockSummary(block(overrides))).toBe(summary);
  });
});
