// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { openedWindow } from './openedWindow';

describe('openedWindow', () => {
  it.each([
    { terminal: 'ghostty', want: 'Opened a ghostty window' },
    { terminal: 'alacritty', want: 'Opened an alacritty window' },
    { terminal: undefined, want: 'Opened a terminal window' },
  ])('says $want', ({ terminal, want }) => {
    expect(openedWindow(terminal)).toBe(want);
  });
});
