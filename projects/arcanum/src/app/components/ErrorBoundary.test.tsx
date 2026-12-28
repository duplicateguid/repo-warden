import { useEffect } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { ErrorBoundary, type ErrorBoundaryScope } from './ErrorBoundary';

const reportUsage = vi.hoisted(() => vi.fn());
vi.mock('../api/client', () => ({ reportUsage }));

const HEALTHY_TEXT = 'healthy';
const child = { throws: false, thrown: undefined as unknown, mounts: 0 };

function Child() {
  if (child.throws) throw child.thrown;
  useEffect(() => { child.mounts += 1; }, []);
  return <div>{HEALTHY_TEXT}</div>;
}

function crashWith(thrown: unknown) {
  child.throws = true;
  child.thrown = thrown;
}

function boundary(resetKey?: string, scope: ErrorBoundaryScope = 'view') {
  return (
    <ErrorBoundary name="Test view" scope={scope} resetKey={resetKey}>
      <Child />
    </ErrorBoundary>
  );
}

describe('ErrorBoundary', () => {
  beforeEach(() => {
    child.throws = false;
    child.mounts = 0;
    reportUsage.mockReset();
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('renders healthy children', () => {
    render(boundary());
    expect(screen.getByText(HEALTHY_TEXT)).toBeInTheDocument();
  });

  it.each([
    { name: 'an Error', thrown: new Error('boom'), message: 'boom' },
    { name: 'an Error without a message', thrown: new Error(''), message: 'An unexpected error occurred' },
    { name: 'null', thrown: null, message: 'An unexpected error occurred' },
  ])('shows and logs a crash that threw $name', ({ thrown, message }) => {
    crashWith(thrown);
    render(boundary());

    expect(screen.getByRole('alert')).toHaveTextContent('Test view crashed');
    expect(screen.getByText(message)).toBeInTheDocument();
    expect(console.error).toHaveBeenCalledWith('[Test view] Render error:', thrown, expect.any(String));
  });

  it('counts the caught error in the usage statistics once', () => {
    crashWith(new Error('boom'));
    render(boundary());
    expect(reportUsage.mock.calls).toEqual([[{ kind: 'error', source: 'UI', message: 'boom' }]]);
  });

  it.each<{ scope: ErrorBoundaryScope }>([{ scope: 'view' }, { scope: 'app' }])(
    'reloads the page from the $scope fallback',
    ({ scope }) => {
      const reload = vi.fn();
      vi.stubGlobal('location', { ...globalThis.location, reload });
      crashWith(new Error('boom'));
      render(boundary(undefined, scope));

      fireEvent.click(screen.getByRole('button', { name: 'Reload' }));

      expect(reload).toHaveBeenCalledTimes(1);
    },
  );

  it('renders a tab again without reloading the page', () => {
    crashWith(new Error('boom'));
    render(boundary(undefined, 'tab'));
    expect(screen.queryByRole('button', { name: 'Reload' })).not.toBeInTheDocument();

    child.throws = false;
    fireEvent.click(screen.getByRole('button', { name: 'Try Again' }));

    expect(screen.getByText(HEALTHY_TEXT)).toBeInTheDocument();
  });

  it('recovers when the reset key changes, and only then', () => {
    crashWith(new Error('boom'));
    const { rerender } = render(boundary('a'));
    child.throws = false;

    rerender(boundary('a'));
    expect(screen.getByRole('alert')).toBeInTheDocument();

    rerender(boundary('b'));
    expect(screen.getByText(HEALTHY_TEXT)).toBeInTheDocument();
  });

  it('keeps healthy children mounted when the reset key changes', () => {
    const { rerender } = render(boundary('a'));
    rerender(boundary('b'));
    expect(child.mounts).toBe(1);
  });

  it('shows a crash that happens in the same update as the key change once', () => {
    const { rerender } = render(boundary('a'));
    crashWith(new Error('boom'));

    rerender(boundary('b'));

    expect(screen.getByRole('alert')).toBeInTheDocument();
    expect(reportUsage).toHaveBeenCalledTimes(1);
  });
});
