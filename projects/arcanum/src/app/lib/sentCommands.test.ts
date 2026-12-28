import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { isCurrentHistoryEntry, markCommandSent, wasCommandSent } from './sentCommands';

const at = (key: string) => ({ key, pathname: '/repo/a', search: '', hash: '', state: null });

beforeEach(() => sessionStorage.clear());
afterEach(() => globalThis.history.replaceState(null, '', '/'));

describe('isCurrentHistoryEntry', () => {
  it.each([
    { name: 'the same entry', state: { key: 'one' }, expected: true },
    { name: 'another entry', state: { key: 'two' }, expected: false },
    { name: 'an entry the router did not make', state: null, expected: false },
  ])('is $expected on $name', ({ state, expected }) => {
    globalThis.history.replaceState(state, '', '/');

    expect(isCurrentHistoryEntry(at('one'))).toBe(expected);
  });
});

describe('sent commands', () => {
  it('are remembered per history entry', () => {
    markCommandSent(at('one'));

    expect(wasCommandSent(at('one'))).toBe(true);
    expect(wasCommandSent(at('two'))).toBe(false);
  });
});
