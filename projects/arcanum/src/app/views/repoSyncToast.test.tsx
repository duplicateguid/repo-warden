import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import { showSyncBlocked, showSyncFailures } from './repoSyncToast';

const toastMock = vi.hoisted(() => ({
  custom: vi.fn(),
  dismiss: vi.fn(),
}));

vi.mock('sonner', () => ({
  toast: toastMock,
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.spyOn(Date, 'now').mockReturnValue(1_234);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('showSyncFailures', () => {
  it('shows a non-paginated failure toast for one failure and dismisses it', () => {
    showSyncFailures([{ name: 'repo-one', detail: 'merge conflict' }]);

    expect(toastMock.custom).toHaveBeenCalledWith(expect.any(Function), {
      id: 'sync-failures-1234',
      duration: Infinity,
      position: 'bottom-right',
    });

    const renderToast = toastMock.custom.mock.calls[0][0] as () => React.ReactElement;
    const { container } = render(renderToast());

    expect(screen.getByText('Sync Failures (1)')).toBeInTheDocument();
    expect(screen.getByText('repo-one')).toBeInTheDocument();
    expect(screen.getByText('merge conflict')).toHaveAttribute('title', 'merge conflict');
    expect(screen.queryByText('1 of 1')).not.toBeInTheDocument();
    expect(container.querySelectorAll('button')).toHaveLength(1);

    fireEvent.click(container.querySelector('button')!);
    expect(toastMock.dismiss).toHaveBeenCalledWith('sync-failures-1234');
  });

  it('lists blocked repositories under their own title', () => {
    showSyncBlocked([{ name: 'repo-one', detail: '1 uncommitted change: a.ts' }]);

    expect(toastMock.custom).toHaveBeenCalledWith(expect.any(Function), expect.objectContaining({ id: 'sync-blocked-1234' }));
    render((toastMock.custom.mock.calls[0][0] as () => React.ReactElement)());
    expect(screen.getByText("Can't sync (1)")).toBeInTheDocument();
    expect(screen.getByText('1 uncommitted change: a.ts')).toBeInTheDocument();
  });

  it('pages through multiple failures and bounds previous/next navigation', () => {
    showSyncFailures([
      { name: 'repo-one', detail: 'merge conflict' },
      { name: 'repo-two', detail: 'push rejected' },
      { name: 'repo-three', detail: 'missing upstream' },
    ]);

    const renderToast = toastMock.custom.mock.calls[0][0] as () => React.ReactElement;
    const { container } = render(renderToast());
    const [previous, next, close] = Array.from(container.querySelectorAll('button'));

    expect(screen.getByText('1 of 3')).toBeInTheDocument();
    expect(screen.getByText('repo-one')).toBeInTheDocument();
    expect(previous).toBeDisabled();
    expect(next).not.toBeDisabled();

    fireEvent.click(next);
    expect(screen.getByText('2 of 3')).toBeInTheDocument();
    expect(screen.getByText('repo-two')).toBeInTheDocument();
    expect(previous).not.toBeDisabled();

    fireEvent.click(next);
    expect(screen.getByText('3 of 3')).toBeInTheDocument();
    expect(screen.getByText('repo-three')).toBeInTheDocument();
    expect(next).toBeDisabled();

    fireEvent.click(next);
    expect(screen.getByText('3 of 3')).toBeInTheDocument();

    fireEvent.click(previous);
    expect(screen.getByText('2 of 3')).toBeInTheDocument();

    fireEvent.click(close);
    expect(toastMock.dismiss).toHaveBeenCalledWith('sync-failures-1234');
  });
});
