import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { FamiliarsResponse } from '../api/client';
import { ShellProvider } from '../shell/ShellContext';
import { FIXTURE_FAMILIARS } from '../skins/fixtureFamiliars';
import { FamiliarsView } from './FamiliarsView';

const mocks = vi.hoisted(() => ({ topbar: vi.fn() }));

vi.mock('../shell/ShellContext', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../shell/ShellContext')>()),
  useTopbar: mocks.topbar,
}));
vi.mock('../skins/SkinSlot', () => ({ SkinSlot: ({ name }: { name: string }) => <output>{name}</output> }));

function renderView(url = '/familiars', data: FamiliarsResponse | null = FIXTURE_FAMILIARS) {
  return render(
    <ShellProvider>
      <MemoryRouter initialEntries={[url]}>
        <FamiliarsView familiars={{ data, available: true, loading: false, error: '', reload: vi.fn() }} />
      </MemoryRouter>
    </ShellProvider>,
  );
}

describe('FamiliarsView', () => {
  beforeEach(() => mocks.topbar.mockClear());

  it.each([
    { on: 'the fixture', data: FIXTURE_FAMILIARS, subtitle: '4 agent sessions' },
    { on: 'one session', data: { ...FIXTURE_FAMILIARS, rows: FIXTURE_FAMILIARS.rows.slice(0, 1), unattached: [] }, subtitle: '1 agent session' },
    { on: 'nothing loaded', data: null, subtitle: undefined },
  ])('publishes the session count and the search box, on $on', ({ data, subtitle }) => {
    renderView('/familiars', data);
    expect(mocks.topbar).toHaveBeenLastCalledWith(expect.objectContaining({ subtitle, showSearch: true }));
    expect(screen.getByText('familiarList')).toBeInTheDocument();
  });
});
