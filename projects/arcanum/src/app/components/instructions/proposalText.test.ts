import { describe, expect, it } from 'vitest';
import { proposalFixture } from './passFixtures';
import { isPreview, passLabel, proposalTitle, reasonText } from './proposalText';

describe('reasonText', () => {
  const moves = 'Moves the text of a.md and b.md into AGENTS.md and removes the sources. Two lines were left out.';
  it.each([
    { pass: 'remove', status: 'applied', reason: 'Removes a.md.', want: 'Removed a.md.' },
    { pass: 'remove', status: 'applied', reason: 'Removes a.md, whose text AGENTS.md already holds.', want: 'Removed a.md, whose text AGENTS.md already holds.' },
    {
      pass: 'migrate',
      status: 'applied',
      reason: moves,
      want: 'Moved the text of a.md and b.md into AGENTS.md and removed the sources. Two lines were left out.',
    },
    { pass: 'migrate', status: 'open', reason: moves, want: moves },
    // An agent's own words are never changed.
    { pass: 'tighten', status: 'applied', reason: 'Removes what was said twice.', want: 'Removes what was said twice.' },
  ] as const)('words a $pass that is $status: $want', ({ want, ...fields }) => {
    expect(reasonText(proposalFixture(fields))).toBe(want);
  });
});

describe('isPreview', () => {
  it.each([
    { pass: 'remove', status: 'open', want: true },
    { pass: 'migrate', status: 'open', want: true },
    { pass: 'tighten', status: 'open', want: false },
    { pass: 'remove', status: 'applied', want: false },
    { pass: 'remove', status: 'unfinished', want: false },
  ] as const)('is $want for a $pass that is $status', ({ want, ...fields }) => {
    expect(isPreview(proposalFixture(fields))).toBe(want);
  });
});

describe('proposalTitle', () => {
  const two = [
    { path: 'a', action: 'change' as const },
    { path: 'b', action: 'remove' as const },
  ];
  it.each([
    { fields: {}, want: '~/.claude/CLAUDE.md · Shorten' },
    { fields: { repoId: 'kite', files: two, pass: 'migrate' }, want: 'Kite · Move into AGENTS.md' },
    { fields: { repoId: 'gone', pass: '' }, want: 'gone · ~/.claude/CLAUDE.md' },
  ])('is $want', ({ fields, want }) => {
    expect(proposalTitle(proposalFixture(fields), [{ id: 'kite', name: 'Kite' }])).toBe(want);
  });

  it('names a pass it does not know as the server does', () => expect(passLabel('later')).toBe('later'));
});
