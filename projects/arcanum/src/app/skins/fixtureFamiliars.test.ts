// @vitest-environment node
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';

import { WORKTREE_STATES } from '../api/client';
import { FIXTURE_FAMILIARS } from './fixtureFamiliars';

const JSON_FIXTURE = resolve(__dirname, '../../../internal/familiar/testdata/familiars.json');

describe('familiars fixture', () => {
  it('equals the fixture the backend tests read', () => {
    expect(FIXTURE_FAMILIARS).toStrictEqual(JSON.parse(readFileSync(JSON_FIXTURE, 'utf8')));
  });

  it('has one row per state, in urgency order, and an unattached session', () => {
    expect(FIXTURE_FAMILIARS.rows.map((row) => row.state)).toEqual([...WORKTREE_STATES]);
    expect(FIXTURE_FAMILIARS.unattached).not.toHaveLength(0);
  });
});
