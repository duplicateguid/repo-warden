import { act, fireEvent, render, screen } from '@testing-library/react';
import { toast } from 'sonner';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FamiliarFreshness, RELOAD_MS } from './FamiliarFreshness';

const mocks = vi.hoisted(() => ({ refreshFamiliars: vi.fn() }));

vi.mock('../../api/client', () => ({ api: { refreshFamiliars: mocks.refreshFamiliars } }));
vi.mock('sonner', () => ({ toast: { error: vi.fn() } }));

const NOW = new Date('2026-12-26T12:00:00Z');
const ago = (seconds: number) => new Date(NOW.getTime() - seconds * 1000).toISOString();
const button = () => screen.getByRole('button', { name: 'Refresh Familiars' });
const lines = () => Array.from(document.querySelectorAll('p span'), (line) => line.textContent);

describe('FamiliarFreshness', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(NOW);
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.resetAllMocks();
  });

  it.each([
    { sessions: ago(2), worktrees: ago(240), want: ['Sessions checked 2s ago', 'worktrees read 4m ago'] },
    { sessions: ago(-5), worktrees: ago(3 * 3600), want: ['Sessions checked 0s ago', 'worktrees read 3h ago'] },
    { sessions: undefined, worktrees: ago(5 * 86400), want: ['worktrees read 5d ago'] },
    { sessions: ago(59), worktrees: undefined, want: ['Sessions checked 59s ago'] },
    { sessions: undefined, worktrees: undefined, want: [] },
  ])('shows $want', ({ sessions, worktrees, want }) => {
    render(<FamiliarFreshness sessionsCheckedAt={sessions} worktreesReadAt={worktrees} onReload={vi.fn()} />);
    expect(lines()).toEqual(want);
  });

  it('gives each time exactly in its title', () => {
    const at = ago(2);
    render(<FamiliarFreshness sessionsCheckedAt={at} onReload={vi.fn()} />);
    expect(screen.getByText(/Sessions checked/)).toHaveAttribute('title', new Date(at).toLocaleString());
  });

  it('ages the times as time passes and reloads periodically', () => {
    const onReload = vi.fn();
    render(<FamiliarFreshness sessionsCheckedAt={ago(2)} onReload={onReload} />);
    act(() => { vi.advanceTimersByTime(3000); });
    expect(lines()).toEqual(['Sessions checked 5s ago']);
    expect(onReload).not.toHaveBeenCalled();
    act(() => { vi.advanceTimersByTime(RELOAD_MS - 3000); });
    expect(onReload).toHaveBeenCalledOnce();
  });

  it('spins while refreshing, then reloads', async () => {
    let finish!: () => void;
    mocks.refreshFamiliars.mockReturnValue(new Promise<void>((resolve) => { finish = resolve; }));
    const onReload = vi.fn();
    render(<FamiliarFreshness onReload={onReload} />);
    fireEvent.click(button());
    expect(button()).toBeDisabled();
    expect(button().querySelector('svg')).toHaveClass('animate-spin');
    await act(async () => { finish(); });
    expect(button()).toBeEnabled();
    expect(button().querySelector('svg')).not.toHaveClass('animate-spin');
    expect(onReload).toHaveBeenCalledOnce();
    expect(toast.error).not.toHaveBeenCalled();
  });

  it.each([
    { thrown: new Error('registry unreadable'), want: 'Failed to refresh familiars: registry unreadable' },
    { thrown: 'nope', want: 'Failed to refresh familiars: nope' },
  ])('reports $want in a toast and still reloads', async ({ thrown, want }) => {
    mocks.refreshFamiliars.mockRejectedValue(thrown);
    const onReload = vi.fn();
    render(<FamiliarFreshness onReload={onReload} />);
    await act(async () => { fireEvent.click(button()); });
    expect(toast.error).toHaveBeenCalledWith(want);
    expect(button()).toBeEnabled();
    expect(onReload).toHaveBeenCalledOnce();
  });
});
