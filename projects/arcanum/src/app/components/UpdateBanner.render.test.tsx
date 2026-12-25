import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { UpdateBanner } from './UpdateBanner';

const apiMock = vi.hoisted(() => ({
  getChangelog: vi.fn(),
}));

vi.mock('../api/client', () => ({
  api: apiMock,
}));

vi.mock('@loom/ui/button', () => ({
  Button: ({ children, ...props }: React.ButtonHTMLAttributes<HTMLButtonElement>) => (
    <button {...props}>{children}</button>
  ),
}));

vi.mock('@loom/ui/dialog', () => ({
  Dialog: ({ open, children }: { open: boolean; children: React.ReactNode }) => (open ? <div role="dialog">{children}</div> : null),
  DialogContent: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DialogHeader: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DialogTitle: ({ children, ...props }: React.HTMLAttributes<HTMLHeadingElement>) => <h2 {...props}>{children}</h2>,
}));

const LAST_KNOWN_VERSION_KEY = 'arcanum-last-known-version';
const store = new Map<string, string>();

function installLocalStorage(overrides: Partial<Storage> = {}) {
  const storage = {
    getItem: vi.fn((key: string) => (store.has(key) ? store.get(key)! : null)),
    setItem: vi.fn((key: string, value: string) => {
      store.set(key, String(value));
    }),
    removeItem: vi.fn((key: string) => {
      store.delete(key);
    }),
    clear: vi.fn(() => {
      store.clear();
    }),
    ...overrides,
  };

  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: storage,
  });

  return storage;
}

describe('UpdateBanner render states', () => {
  beforeEach(() => {
    vi.unstubAllGlobals();
    vi.clearAllMocks();
    store.clear();
    installLocalStorage();
  });

  it('shows the stale update banner and invokes the refresh handler', () => {
    const reload = vi.fn();
    vi.stubGlobal('location', { ...globalThis.location, reload });

    render(<UpdateBanner isStale serverVersion="2.0.0" buildVersion="1.0.0" />);

    expect(screen.getByText(/Arcanum has been updated to/i)).toBeInTheDocument();
    expect(screen.getByText('v2.0.0')).toBeInTheDocument();

    const banner = screen.getByRole('status', { name: 'Application update' });
    expect(banner).toHaveAttribute('aria-live', 'polite');
    expect(banner).not.toHaveAttribute('inert');

    expect(() => fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))).not.toThrow();
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('keeps the stale banner collapsed when no server update is available', () => {
    render(<UpdateBanner isStale={false} serverVersion={null} buildVersion="1.0.0" />);

    // Found by its role rather than by the utility class that happens to
    // collapse it: `hidden: true` is what includes an element that the
    // accessibility tree excludes, so this says "still mounted, still not
    // announced" without depending on how the collapse is styled.
    expect(screen.getByRole('status', { hidden: true })).toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(apiMock.getChangelog).not.toHaveBeenCalled();
    expect(globalThis.localStorage.getItem(LAST_KNOWN_VERSION_KEY)).toBe('1.0.0');
  });

  it('takes the collapsed banner out of the tab order and the accessibility tree', () => {
    render(<UpdateBanner isStale={false} serverVersion={null} buildVersion="1.0.0" />);

    // The banner stays mounted so it can slide in, so its off-screen Refresh
    // button would otherwise be the first thing Tab reaches on the page.
    const banner = screen.getByRole('status', { hidden: true });
    expect(banner).toHaveAttribute('inert');
    expect(banner).toHaveAttribute('aria-hidden', 'true');
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Refresh' })).not.toBeInTheDocument();
  });

  it('opens what is new, loads release notes, and closes the dialog', async () => {
    store.set(LAST_KNOWN_VERSION_KEY, '1.0.0');
    let resolveChangelog!: (value: { body: string }) => void;
    apiMock.getChangelog.mockReturnValue(new Promise((resolve) => {
      resolveChangelog = resolve;
    }));

    render(<UpdateBanner isStale={false} serverVersion={null} buildVersion="1.1.0" />);

    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: "What's New in v1.1.0" })).toBeInTheDocument();
    expect(await screen.findByText('Loading release notes...')).toBeInTheDocument();
    resolveChangelog({ body: 'Highlights\n- Faster cluster loading' });
    expect(await screen.findByText(/Faster cluster loading/)).toBeInTheDocument();
    expect(apiMock.getChangelog).toHaveBeenCalledWith('1.1.0');
    expect(globalThis.localStorage.getItem(LAST_KNOWN_VERSION_KEY)).toBe('1.1.0');

    fireEvent.click(screen.getByRole('button', { name: 'Got it' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('falls back when changelog loading fails', async () => {
    store.set(LAST_KNOWN_VERSION_KEY, '1.1.0');
    apiMock.getChangelog.mockRejectedValue(new Error('network unavailable'));

    render(<UpdateBanner isStale={false} serverVersion={null} buildVersion="1.2.0" />);

    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(await screen.findByText('Release notes unavailable.')).toBeInTheDocument();
  });

  it('ignores empty build versions and localStorage failures', () => {
    render(<UpdateBanner isStale={false} serverVersion={null} buildVersion="" />);
    expect(apiMock.getChangelog).not.toHaveBeenCalled();
    expect(globalThis.localStorage.setItem).not.toHaveBeenCalled();

    installLocalStorage({
      getItem: vi.fn(() => {
        throw new Error('storage disabled');
      }),
    });
    render(<UpdateBanner isStale={false} serverVersion={null} buildVersion="1.3.0" />);

    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});
