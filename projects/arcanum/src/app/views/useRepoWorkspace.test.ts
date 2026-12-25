import { describe, expect, it } from 'vitest';
import { actionErrorMessage } from './useRepoWorkspace';

describe('actionErrorMessage', () => {
  it.each([
    [new Error('disk full'), 'disk full'],
    [new TypeError('bad type'), 'bad type'],
    ['plain string', 'Unknown error'],
    [null, 'Unknown error'],
    [undefined, 'Unknown error'],
    [{ message: 'looks like an error' }, 'Unknown error'],
  ])('maps %o to a message', (err, expected) => {
    expect(actionErrorMessage(err)).toBe(expected);
  });
});
