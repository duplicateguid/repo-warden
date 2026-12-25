import { describe, expect, it, beforeEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import { MemoryRouter, Routes, Route, useLocation } from 'react-router';
import { useEscapeToHome } from './useEscapeToHome';

function LocationProbe() {
  const location = useLocation();
  return <span data-testid="path">{location.pathname}</span>;
}

function Harness() {
  useEscapeToHome();
  return (
    <Routes>
      <Route path="/" element={<div>home</div>} />
      <Route
        path="/settings"
        element={
          <div>
            <span>settings</span>
            <input aria-label="field" />
          </div>
        }
      />
    </Routes>
  );
}

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <LocationProbe />
      <Harness />
    </MemoryRouter>,
  );
}

function pressEscape(target: Element | Document = document) {
  fireEvent.keyDown(target, { key: 'Escape' });
}

describe('useEscapeToHome', () => {
  beforeEach(() => {
    document.body.innerHTML = '';
  });

  it('navigates to the home route on Escape from another destination', () => {
    renderAt('/settings');
    expect(screen.getByTestId('path')).toHaveTextContent('/settings');
    pressEscape();
    expect(screen.getByTestId('path')).toHaveTextContent('/');
  });

  it('does nothing when already on the home route', () => {
    renderAt('/');
    pressEscape();
    expect(screen.getByTestId('path')).toHaveTextContent('/');
    expect(screen.getByText('home')).toBeInTheDocument();
  });

  it('ignores Escape while a text field is focused', () => {
    renderAt('/settings');
    const input = screen.getByLabelText('field');
    input.focus();
    fireEvent.keyDown(input, { key: 'Escape' });
    expect(screen.getByTestId('path')).toHaveTextContent('/settings');
  });

  it('defers to an open overlay (dialog) and does not navigate', () => {
    renderAt('/settings');
    const dialog = document.createElement('div');
    dialog.setAttribute('role', 'dialog');
    dialog.setAttribute('data-state', 'open');
    document.body.appendChild(dialog);
    pressEscape();
    expect(screen.getByTestId('path')).toHaveTextContent('/settings');
  });

  it('ignores events that were already handled', () => {
    renderAt('/settings');
    const blocker = (e: KeyboardEvent) => { if (e.key === 'Escape') e.preventDefault(); };
    window.addEventListener('keydown', blocker, { capture: true });
    const event = new KeyboardEvent('keydown', { key: 'Escape', cancelable: true, bubbles: true });
    window.dispatchEvent(event);
    window.removeEventListener('keydown', blocker, { capture: true } as EventListenerOptions);
    expect(screen.getByTestId('path')).toHaveTextContent('/settings');
  });
});
