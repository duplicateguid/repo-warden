// @vitest-environment node
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defaultNotificationPreferences, type NotificationPreferences } from './notification-types';
import {
  cachedPreferences,
  readPreferencesOrdered,
  resetPreferencesIoState,
  writePreferencesOrdered,
} from './notification-preferences-io';

const apiMock = vi.hoisted(() => ({
  getNotificationPreferences: vi.fn(),
  updateNotificationPreferences: vi.fn(),
}));

vi.mock('../api/notifications', () => apiMock);

function prefsWith(overrides: Partial<NotificationPreferences>): NotificationPreferences {
  return { ...defaultNotificationPreferences(), ...overrides };
}

const fromServer = prefsWith({ mutedTypes: ['from-server'] });
const edited = prefsWith({ enabled: false });
const normalised = prefsWith({ enabled: false, mutedTypes: ['normalised'] });

interface Deferred<T> {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (reason?: unknown) => void;
}

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

/** Let every already-settled microtask link in the shared chain run. */
async function flush(): Promise<void> {
  for (let i = 0; i < 20; i++) await Promise.resolve();
}

beforeEach(() => {
  vi.clearAllMocks();
  resetPreferencesIoState();
  apiMock.getNotificationPreferences.mockResolvedValue(fromServer);
  apiMock.updateNotificationPreferences.mockResolvedValue(normalised);
});

describe('notification preferences io', () => {
  it('starts with no cached snapshot', () => {
    expect(cachedPreferences()).toBeNull();
  });

  it('applies and caches an uncontested read', async () => {
    await expect(readPreferencesOrdered()).resolves.toEqual(fromServer);
    expect(cachedPreferences()).toEqual(fromServer);
  });

  it('propagates a failed read without caching', async () => {
    apiMock.getNotificationPreferences.mockRejectedValue(new Error('boom'));
    await expect(readPreferencesOrdered()).rejects.toThrow('boom');
    expect(cachedPreferences()).toBeNull();
  });

  it('drops a read that a write issued mid-flight superseded', async () => {
    const read = deferred<NotificationPreferences>();
    apiMock.getNotificationPreferences.mockReturnValue(read.promise);

    const pending = readPreferencesOrdered();
    await flush();
    // The write is newer than anything this read can return.
    const written = writePreferencesOrdered(edited);
    expect(cachedPreferences()).toEqual(edited);
    read.resolve(fromServer);

    await expect(pending).resolves.toBeNull();
    await written;
    expect(cachedPreferences()).toEqual(normalised);
  });

  it('caches the optimistic copy before the write lands, then the server copy', async () => {
    const write = writePreferencesOrdered(edited);
    expect(cachedPreferences()).toEqual(edited);

    await expect(write).resolves.toEqual({ prefs: normalised, failed: false });
    expect(cachedPreferences()).toEqual(normalised);
  });

  it('serialises writes so the server cannot apply them out of order', async () => {
    const first = deferred<NotificationPreferences>();
    apiMock.updateNotificationPreferences.mockReturnValueOnce(first.promise);

    const firstWrite = writePreferencesOrdered(edited);
    const secondWrite = writePreferencesOrdered(normalised);
    await flush();
    expect(apiMock.updateNotificationPreferences).toHaveBeenCalledExactlyOnceWith(edited);

    first.resolve(fromServer);
    await expect(firstWrite).resolves.toEqual({ prefs: null, failed: false });
    await flush();
    expect(apiMock.updateNotificationPreferences).toHaveBeenLastCalledWith(normalised);
    await expect(secondWrite).resolves.toEqual({ prefs: normalised, failed: false });
  });

  it.each([
    ['the newest write fails', 0, true],
    ['a superseded write fails', 1, false],
  ] as const)('reports failure only when %s', async (_name, extraWrites, expectedFailed) => {
    const failing = deferred<NotificationPreferences>();
    apiMock.updateNotificationPreferences.mockReturnValueOnce(failing.promise);

    const write = writePreferencesOrdered(edited);
    for (let i = 0; i < extraWrites; i++) writePreferencesOrdered(normalised);
    failing.reject(new Error('save failed'));

    await expect(write).resolves.toEqual({ prefs: null, failed: expectedFailed });
  });

  it('lets a queued read run after an earlier request rejected', async () => {
    apiMock.updateNotificationPreferences.mockRejectedValue(new Error('save failed'));
    const write = writePreferencesOrdered(edited);

    // A rejected link must not poison the chain for everything behind it.
    await expect(readPreferencesOrdered()).resolves.toEqual(fromServer);
    expect(apiMock.getNotificationPreferences).toHaveBeenCalledTimes(1);
    await write;
  });

  it('issues a write even while an earlier read is still stalled', async () => {
    const stalled = deferred<NotificationPreferences>();
    apiMock.getNotificationPreferences.mockReturnValue(stalled.promise);

    const read = readPreferencesOrdered();
    await flush();

    // A provider/editor read that never settles must not hold the save back.
    await expect(writePreferencesOrdered(edited)).resolves.toEqual({
      prefs: normalised,
      failed: false,
    });
    expect(apiMock.updateNotificationPreferences).toHaveBeenCalledExactlyOnceWith(edited);

    stalled.resolve(fromServer);
    await expect(read).resolves.toBeNull();
    expect(cachedPreferences()).toEqual(normalised);
  });

  it('holds a read behind the writes already pending when it starts', async () => {
    const pendingWrite = deferred<NotificationPreferences>();
    apiMock.updateNotificationPreferences.mockReturnValueOnce(pendingWrite.promise);

    const write = writePreferencesOrdered(edited);
    const read = readPreferencesOrdered();
    await flush();
    expect(apiMock.getNotificationPreferences).not.toHaveBeenCalled();

    pendingWrite.resolve(normalised);
    await write;
    await flush();
    expect(apiMock.getNotificationPreferences).toHaveBeenCalledTimes(1);
    // The read started after the write was issued, so it is not superseded by
    // it: its snapshot already reflects that save.
    await expect(read).resolves.toEqual(fromServer);
  });

  it('does not let a stalled read delay a later read', async () => {
    const stalled = deferred<NotificationPreferences>();
    apiMock.getNotificationPreferences.mockReturnValueOnce(stalled.promise);

    void readPreferencesOrdered();
    await flush();

    await expect(readPreferencesOrdered()).resolves.toEqual(fromServer);
    stalled.resolve(fromServer);
  });

  it('clears the pending write tail on reset', async () => {
    const stuck = deferred<NotificationPreferences>();
    apiMock.updateNotificationPreferences.mockReturnValueOnce(stuck.promise);
    void writePreferencesOrdered(edited);

    resetPreferencesIoState();
    // A write left pending by a torn-down test must not gate the next one.
    await expect(readPreferencesOrdered()).resolves.toEqual(fromServer);
    stuck.resolve(normalised);
  });

  it('clears the cache and the write sequence on reset', async () => {
    await writePreferencesOrdered(edited);
    expect(cachedPreferences()).toEqual(normalised);

    resetPreferencesIoState();
    expect(cachedPreferences()).toBeNull();
    await expect(readPreferencesOrdered()).resolves.toEqual(fromServer);
  });
});
