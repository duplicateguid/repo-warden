import { act, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router';
import { useDeepLinkNavigation } from './useDeepLinkNavigation';
import { requestDeepLink } from '../lib/deepLinkNavigation';

/**
 * The other end of the bridge: a request raised from above the router actually
 * moves the app. Without this the deep link would be a well-tested message
 * nobody delivers.
 */

function Probe() {
  useDeepLinkNavigation();
  const location = useLocation();
  return <span data-testid="here">{location.pathname + location.search}</span>;
}

function renderApp() {
  return render(
    <MemoryRouter initialEntries={['/']}>
      <Probe />
      <Routes>
        <Route path="/" element={<span>home</span>} />
        <Route path="/settings" element={<span>settings</span>} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('useDeepLinkNavigation', () => {
  it('navigates to a requested deep link', () => {
    renderApp();
    expect(screen.getByTestId('here')).toHaveTextContent('/');

    let delivered = false;
    act(() => {
      delivered = requestDeepLink('/settings?section=updates&source=test');
    });
    expect(delivered).toBe(true);

    expect(screen.getByTestId('here').textContent)
      .toBe('/settings?section=updates&source=test');
    expect(screen.getByText('settings')).toBeInTheDocument();
  });

  it('stops listening once unmounted, so a late request moves nothing', () => {
    const { unmount } = renderApp();
    unmount();
    expect(requestDeepLink('/settings')).toBe(false);
  });

  it('leaves a request that may not be followed alone', () => {
    renderApp();
    let delivered = true;
    act(() => {
      delivered = requestDeepLink('https://example.com/settings');
    });
    expect(delivered).toBe(false);
    expect(screen.getByTestId('here')).toHaveTextContent('/');
  });

  it('performs each request rather than only the first', () => {
    renderApp();
    act(() => {
      requestDeepLink('/settings?requestId=$one');
    });
    act(() => {
      requestDeepLink('/settings?requestId=$two');
    });
    expect(screen.getByTestId('here').textContent).toBe('/settings?requestId=$two');
  });

  it('moves nothing on its own', () => {
    renderApp();
    expect(screen.getByTestId('here')).toHaveTextContent('/');
    expect(screen.getByText('home')).toBeInTheDocument();
  });
});
