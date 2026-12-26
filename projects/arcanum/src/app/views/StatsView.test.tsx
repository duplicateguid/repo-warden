import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { UsageReport } from '../api/client';

const apiMock = vi.hoisted(() => ({ getUsageReport: vi.fn(), resetUsage: vi.fn() }));
const confirmMock = vi.hoisted(() => vi.fn());
const toastMock = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
const topbarMock = vi.hoisted(() => vi.fn());

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('@loom/ui/confirm-dialog', () => ({ useConfirmDialog: () => [null, confirmMock] }));
vi.mock('sonner', () => ({ toast: toastMock }));
vi.mock('../shell/ShellContext', () => ({ useTopbar: topbarMock }));

import { renderUnderSkin } from '../skins/primitives/skinFixture';
import { OpenSurfaces } from '../skins/primitives/Surface';
import { StatsView } from './StatsView';

// The existing cases describe the panel layout, which is the Ledger one.
const render = (ui: React.ReactNode) => renderUnderSkin('ledger', ui);

const now = new Date().toISOString();

function report(overrides: Partial<UsageReport> = {}): UsageReport {
  return {
    since: '2026-12-10T08:00:00',
    features: [
      { name: 'Repositories view', count: 30, last: now },
      { name: 'Codex view', count: 10, last: now },
    ],
    errors: [{ source: 'API', message: 'POST /prs/merge: unauthorized', count: 12, last: now }],
    cantrips: [
      { name: 'fetch-all', runs: 21, failed: 9, medianMs: 8200, last: now },
      { name: 'copy-branch', runs: 11, failed: 0, medianMs: 100, last: now },
    ],
    days: [
      { date: '2026-12-23', count: 5 },
      { date: '2026-12-24', count: 20 },
    ],
    ...overrides,
  };
}

describe('StatsView', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    apiMock.getUsageReport.mockResolvedValue(report());
  });

  it('shows usage, cantrips, errors and the per-day chart', async () => {
    render(<StatsView />);

    const features = await screen.findByRole('region', { name: 'Feature usage' });
    expect(within(features).getByText('Repositories view')).toBeInTheDocument();
    expect(within(features).getByTitle('75%')).toBeInTheDocument();
    expect(within(features).getByText('75%')).toBeInTheDocument();
    const cantrips = screen.getByRole('region', { name: 'Cantrips' });
    expect(within(cantrips).getByText('8.2s')).toBeInTheDocument();
    expect(within(cantrips).getByText('9')).toHaveClass('text-[var(--arc-accent-red)]');
    expect(within(screen.getByRole('region', { name: 'Errors, grouped' })).getByText('POST /prs/merge: unauthorized')).toBeInTheDocument();
    const bars = within(screen.getByRole('list', { name: 'Actions per day' })).getAllByRole('listitem');
    expect(bars.map((bar) => bar.getAttribute('aria-label'))).toEqual(['23 Dec: 5', '24 Dec: 20']);
    expect(screen.getByText('most in a day: 20')).toBeInTheDocument();
    // The hooks the skin stylesheets draw the chart window with.
    const chart = screen.getByText('most in a day: 20').closest('.arc-chart-window') as HTMLElement;
    expect(chart).toContainElement(bars[0]);
    for (const bar of bars) expect(bar).toHaveClass('arc-chart-bar');
    expect(topbarMock).toHaveBeenLastCalledWith({ subtitle: 'Recorded on this machine only · since 10 Dec', showSearch: false });
  });

  it('draws the chart as a card beside the tables on a paper skin', async () => {
    localStorage.clear();
    renderUnderSkin('tarot', <StatsView />);

    const card = (await screen.findByText('25 actions')).closest('.arc-entity') as HTMLElement;
    expect(card).toHaveClass('arc-paper');
    expect(within(card).getByText('Last 14 days')).toBeInTheDocument();
    const bars = within(within(card).getByTestId('sigil-arch')).getAllByRole('listitem');
    expect(bars.map((bar) => bar.getAttribute('aria-label'))).toEqual(['23 Dec: 5', '24 Dec: 20']);
    expect(within(card).getByText('Most in a day').nextElementSibling).toHaveTextContent('20');
    expect(within(card).getByText('Days with activity').nextElementSibling).toHaveTextContent('2 of 2');
    expect(screen.queryByText('most in a day: 20')).not.toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Feature usage' })).toBeInTheDocument();
  });

  it('lets the name column of each table take the spare width, so no table scrolls sideways', async () => {
    renderUnderSkin('tarot', <StatsView />);

    for (const name of ['Repositories view', 'fetch-all', 'POST /prs/merge: unauthorized']) {
      expect((await screen.findByText(name)).closest('td')).toHaveAttribute('data-grow');
    }
  });

  it('stacks the tables at full width on a paper skin, drawn open', async () => {
    renderUnderSkin('tarot', <OpenSurfaces><StatsView /></OpenSurfaces>);

    const features = await screen.findByRole('region', { name: 'Feature usage' });
    expect(features).toHaveClass('arc-block');
    expect(features.parentElement).toHaveClass('flex-col');
    expect(features.parentElement).not.toHaveClass('grid');
    expect(features.nextElementSibling).toBe(screen.getByRole('region', { name: 'Cantrips' }));
  });

  it('draws no chart card when no day is reported', async () => {
    apiMock.getUsageReport.mockResolvedValue(report({ days: [] }));
    renderUnderSkin('tarot', <StatsView />);
    await screen.findByRole('region', { name: 'Feature usage' });
    expect(screen.queryByTestId('sigil-arch')).not.toBeInTheDocument();
  });

  it('says so when nothing is recorded', async () => {
    apiMock.getUsageReport.mockResolvedValue(report({ features: [], errors: [], cantrips: [], days: [{ date: '2026-12-24', count: 0 }] }));
    render(<StatsView />);
    expect(await screen.findByText('Nothing used yet.')).toBeInTheDocument();
    expect(screen.getByText('No cantrips run yet.')).toBeInTheDocument();
    expect(screen.getByText('No errors recorded.')).toBeInTheDocument();
    expect(screen.getByText('most in a day: 0')).toBeInTheDocument();
  });

  it('reloads when the range changes', async () => {
    render(<StatsView />);
    await screen.findByText('Repositories view');
    expect(apiMock.getUsageReport).toHaveBeenCalledWith(14);
    await userEvent.click(screen.getByRole('button', { name: '30d' }));
    await waitFor(() => expect(apiMock.getUsageReport).toHaveBeenLastCalledWith(30));
    expect(screen.getByRole('button', { name: '30d' })).toHaveAttribute('aria-pressed', 'true');
  });

  it('says so when the stats cannot be loaded', async () => {
    apiMock.getUsageReport.mockRejectedValue(new Error('down'));
    render(<StatsView />);
    expect(await screen.findByText('Could not load the stats.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Export JSON' })).toBeDisabled();
  });

  it('resets only after confirmation', async () => {
    render(<StatsView />);
    await screen.findByText('Repositories view');

    confirmMock.mockResolvedValueOnce(false);
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(apiMock.resetUsage).not.toHaveBeenCalled();

    confirmMock.mockResolvedValueOnce(true);
    apiMock.resetUsage.mockResolvedValueOnce(undefined);
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }));
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Stats reset'));
    expect(apiMock.getUsageReport).toHaveBeenCalledTimes(2);

    confirmMock.mockResolvedValueOnce(true);
    apiMock.resetUsage.mockRejectedValueOnce(new Error('nope'));
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Could not reset the stats'));
  });

  it('exports the report as a JSON file', async () => {
    const createObjectURL = vi.fn(() => 'blob:stats');
    const revokeObjectURL = vi.fn();
    Object.assign(URL, { createObjectURL, revokeObjectURL });
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined);

    render(<StatsView />);
    await screen.findByText('Repositories view');
    await userEvent.click(screen.getByRole('button', { name: 'Export JSON' }));

    expect(createObjectURL).toHaveBeenCalledTimes(1);
    expect(click).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:stats');
    click.mockRestore();
  });
});
