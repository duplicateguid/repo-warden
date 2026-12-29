// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { resolveCardLabel, titleCase, type LabelSources } from './repoLabel';

const ALL: LabelSources = { custom: true, ai: true, state: true };
const STATE = 'The Still';

describe('resolveCardLabel', () => {
  it.each<[string, { custom: string; suggested: string } | undefined, LabelSources, string | null, string | null]>([
    ['a typed label wins', { custom: 'the watcher', suggested: 'the builder' }, ALL, 'the watcher', 'custom'],
    ['the suggestion is next', { custom: '', suggested: 'the builder' }, ALL, 'The Builder', 'ai'],
    ['the state title is last', { custom: '', suggested: '' }, ALL, STATE, 'state'],
    ['a repo with no stored label falls to state', undefined, ALL, STATE, 'state'],
    ['a blank typed label is skipped', { custom: '   ', suggested: 'the builder' }, ALL, 'The Builder', 'ai'],
    ['a typed label is skipped when that source is off', { custom: 'the watcher', suggested: 'the builder' }, { ...ALL, custom: false }, 'The Builder', 'ai'],
    ['a suggestion is skipped when AI is off', { custom: '', suggested: 'the builder' }, { ...ALL, ai: false }, STATE, 'state'],
    ['nothing is shown when every source is off', { custom: 'the watcher', suggested: 'the builder' }, { custom: false, ai: false, state: false }, null, null],
    ['nothing is shown without state and without a stored label', undefined, { ...ALL, state: false }, null, null],
  ])('%s', (_name, label, sources, text, source) => {
    const got = resolveCardLabel(label, STATE, sources);
    expect(got?.text ?? null).toBe(text);
    expect(got?.source ?? null).toBe(source);
  });
});

describe('titleCase', () => {
  it.each([
    ['the repo warden', 'The Repo Warden'],
    ["the gate-keeper's hand", "The Gate-Keeper's Hand"],
    ['Already Fine', 'Already Fine'],
    ['', ''],
  ])('capitalises %j', (input, want) => {
    expect(titleCase(input)).toBe(want);
  });
});
