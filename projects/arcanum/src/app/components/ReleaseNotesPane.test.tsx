import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ReleaseNotesPane, releaseUrlForVersion, releaseTagForVersion } from './ReleaseNotesPane';

const apiMock = vi.hoisted(() => ({
  getChangelog: vi.fn(),
}));

vi.mock('../api/client', () => ({
  api: apiMock,
}));

describe('releaseUrlForVersion', () => {
  it('builds the GitHub release tag URL for a version', () => {
    expect(releaseUrlForVersion('1.2.3')).toBe('https://github.com/duplicateguid/repo-warden/releases/tag/v1.2.3');
  });

  it('does not double the v prefix when the version is already v-prefixed', () => {
    expect(releaseUrlForVersion('v1.2.3')).toBe('https://github.com/duplicateguid/repo-warden/releases/tag/v1.2.3');
  });
});

describe('releaseTagForVersion', () => {
  it('prefixes a bare version with v to match the GitHub tag', () => {
    expect(releaseTagForVersion('0.40.1')).toBe('v0.40.1');
  });

  it('does not double the v prefix when already v-prefixed', () => {
    expect(releaseTagForVersion('v0.40.1')).toBe('v0.40.1');
  });

  it('strips an uppercase V prefix case-insensitively', () => {
    expect(releaseTagForVersion('V0.40.1')).toBe('v0.40.1');
  });
});

describe('ReleaseNotesPane', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('shows a loading state while the changelog request is in flight', () => {
    apiMock.getChangelog.mockReturnValue(new Promise(() => {}));
    render(<ReleaseNotesPane version="1.2.3" onClose={vi.fn()} />);
    expect(screen.getByText('Loading release notes...')).toBeInTheDocument();
  });

  it('fetches and renders the changelog body as markdown', async () => {
    apiMock.getChangelog.mockResolvedValue({ body: '## Highlights\n\n- item one' });
    render(<ReleaseNotesPane version="1.2.3" onClose={vi.fn()} />);

    expect(await screen.findByRole('heading', { name: 'Highlights' })).toBeInTheDocument();
    expect(screen.getByText('item one')).toBeInTheDocument();
    expect(apiMock.getChangelog).toHaveBeenCalledWith('v1.2.3');
  });

  it.each([
    ['a rejected request', () => apiMock.getChangelog.mockRejectedValue(new Error('offline'))],
    ['an empty body', () => apiMock.getChangelog.mockResolvedValue({ body: '' })],
  ])('shows the unavailable message after %s', async (_name, setup) => {
    setup();
    render(<ReleaseNotesPane version="1.2.3" onClose={vi.fn()} />);
    expect(await screen.findByText('Release notes unavailable.')).toBeInTheDocument();
  });

  it('re-fetches when the version prop changes', async () => {
    apiMock.getChangelog.mockResolvedValue({ body: 'notes' });
    const { rerender } = render(<ReleaseNotesPane version="1.2.3" onClose={vi.fn()} />);
    await waitFor(() => expect(apiMock.getChangelog).toHaveBeenCalledWith('v1.2.3'));

    rerender(<ReleaseNotesPane version="1.3.0" onClose={vi.fn()} />);
    await waitFor(() => expect(apiMock.getChangelog).toHaveBeenCalledWith('v1.3.0'));
  });

  it('calls onClose when the close button is clicked', async () => {
    apiMock.getChangelog.mockResolvedValue({ body: 'notes' });
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(<ReleaseNotesPane version="1.2.3" onClose={onClose} />);

    await user.click(await screen.findByRole('button', { name: 'Close release notes' }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('links out to the GitHub release tag for the current version', async () => {
    apiMock.getChangelog.mockResolvedValue({ body: 'notes' });
    render(<ReleaseNotesPane version="1.2.3" onClose={vi.fn()} />);

    const link = await screen.findByRole('link', { name: /View on GitHub/ });
    expect(link).toHaveAttribute('href', 'https://github.com/duplicateguid/repo-warden/releases/tag/v1.2.3');
  });
});
