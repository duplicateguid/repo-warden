// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { errorMessage } from './errorMessage';

describe('errorMessage', () => {
  it.each([
    [new Error('disk full'), 'disk full'],
    [new TypeError('bad type'), 'bad type'],
    [new Error(''), ''],
    ['plain string', 'Unknown error'],
    [null, 'Unknown error'],
    [undefined, 'Unknown error'],
    [{ message: 'looks like an error' }, 'Unknown error'],
  ])('maps %o to a message', (err, expected) => {
    expect(errorMessage(err)).toBe(expected);
  });

  it.each([
    [new Error('disk full'), 'Update failed', 'disk full'],
    [new Error(''), 'Update failed', ''],
    ['plain string', 'Update failed', 'Update failed'],
    [undefined, '', ''],
  ])('maps %o with the fallback %o', (err, fallback, expected) => {
    expect(errorMessage(err, fallback)).toBe(expected);
  });
});
