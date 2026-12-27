import { mkdirSync } from 'node:fs';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { FleetMenu } from './FleetMenu';
import type { Cantrip } from '../api/client';

const confirmMock = vi.hoisted(() => vi.fn());

vi.mock('@loom/ui/confirm-dialog', () => ({
  useConfirmDialog: () => [null, confirmMock],
}));

function makeCantrip(overrides: Partial<Cantrip> = {}): Cantrip {
  return {
    description: 'Fleet cantrip',
    run: 'echo fleet',
    scope: 'all',
    ...overrides,
  };
}

function renderFleetMenu(cantrips: Record<string, Cantrip>, onRunFleetCantrip = vi.fn()) {
  return {
    onRunFleetCantrip,
    user: userEvent.setup(),
    ...render(<FleetMenu cantrips={cantrips} onRunFleetCantrip={onRunFleetCantrip} />),
  };
}

describe('FleetMenu', () => {
  it('shows only the icon, with an accessible name, when compact', () => {
    render(<FleetMenu cantrips={{ sweep: makeCantrip() }} onRunFleetCantrip={vi.fn()} compact />);
    const trigger = screen.getByRole('button', { name: /Fleet actions/ });

    expect(trigger).not.toHaveTextContent('Fleet');
    expect(trigger.className).toContain('w-9');
  });

  beforeAll(() => {
    try {
      mkdirSync('coverage/.tmp', { recursive: true });
    } catch {
      // Vitest can run without coverage in read-only environments.
    }
  });

  beforeEach(() => {
    confirmMock.mockReset();
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => {
      callback(0);
      return 0;
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('renders nothing when no cantrips can run across the fleet', () => {
    const { container } = renderFleetMenu({
      repoOnly: makeCantrip({ description: 'Repo only', scope: 'repo' }),
      automaticFleet: makeCantrip({ description: 'Automatic fleet', trigger: 'auto' }),
    });

    expect(container).toBeEmptyDOMElement();
    expect(screen.queryByRole('button', { name: /fleet/i })).not.toBeInTheDocument();
  });

  it('renders the trigger and lists only manual fleet cantrips grouped by label', async () => {
    const { user } = renderFleetMenu({
      updateDeps: makeCantrip({ description: 'Update dependencies', group: 'Maintenance' }),
      defaultGroup: makeCantrip({ description: '', trigger: 'manual' }),
      repoOnly: makeCantrip({ description: 'Repo only', scope: 'repo' }),
      scheduledFleet: makeCantrip({ description: 'Scheduled fleet', trigger: 'schedule' }),
    });

    await user.click(screen.getByRole('button', { name: /fleet/i }));

    expect(await screen.findByText('Maintenance')).toBeInTheDocument();
    expect(screen.getAllByText('Fleet')).toHaveLength(2);
    expect(screen.getByRole('menuitem', { name: 'Update dependencies' })).toBeInTheDocument();
    expect(screen.getByRole('menuitem', { name: 'defaultGroup' })).toBeInTheDocument();
    expect(screen.queryByText('Repo only')).not.toBeInTheDocument();
    expect(screen.queryByText('Scheduled fleet')).not.toBeInTheDocument();
  }, 15_000);

  it('confirms before running a destructive fleet cantrip', async () => {
    confirmMock.mockResolvedValue(true);
    const { onRunFleetCantrip, user } = renderFleetMenu({
      prune: makeCantrip({ description: 'Prune branches', confirm: true }),
    });

    await user.click(screen.getByRole('button', { name: /fleet/i }));
    await user.click(await screen.findByRole('menuitem', { name: 'Prune branches' }));

    expect(confirmMock).toHaveBeenCalledWith({
      title: 'Run fleet cantrip',
      description: 'Run "Prune branches" across ALL repos?',
      confirmLabel: 'Run',
      variant: 'destructive',
    });
    await waitFor(() => expect(onRunFleetCantrip).toHaveBeenCalledWith('arc cantrip run prune --yes'));
  }, 15_000);

  it('does not run a fleet cantrip when confirmation is cancelled', async () => {
    confirmMock.mockResolvedValue(false);
    const { onRunFleetCantrip, user } = renderFleetMenu({
      prune: makeCantrip({ description: 'Prune branches', confirm: true }),
    });

    await user.click(screen.getByRole('button', { name: /fleet/i }));
    await user.click(await screen.findByRole('menuitem', { name: 'Prune branches' }));

    expect(confirmMock).toHaveBeenCalledOnce();
    expect(onRunFleetCantrip).not.toHaveBeenCalled();
  }, 15_000);
});
