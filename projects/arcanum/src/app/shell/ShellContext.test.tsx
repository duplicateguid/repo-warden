import { describe, expect, it } from 'vitest';
import { render, screen, act } from '@testing-library/react';
import { ShellProvider, TopbarActions, useShell, useTopbar } from './ShellContext';

function SearchProbe() {
  const { searchQuery, setSearchQuery } = useShell();
  return (
    <div>
      <span data-testid="query">{searchQuery || 'empty'}</span>
      <button onClick={() => setSearchQuery('arc')}>set</button>
    </div>
  );
}

function TitlePublisher() {
  useTopbar({ title: 'Settings', subtitle: '3 items', showSearch: false });
  return null;
}

function TopbarProbe() {
  const { topbarMeta } = useShell();
  return (
    <span data-testid="meta">{`${topbarMeta.title ?? 'none'}|${topbarMeta.subtitle ?? 'none'}`}</span>
  );
}

describe('ShellProvider search state', () => {
  it('updates the shared search query via context', async () => {
    render(
      <ShellProvider>
        <SearchProbe />
      </ShellProvider>,
    );
    expect(screen.getByTestId('query')).toHaveTextContent('empty');

    await act(async () => {
      screen.getByText('set').click();
    });
    expect(screen.getByTestId('query')).toHaveTextContent('arc');
  });
});

describe('useTopbar', () => {
  it('publishes the title and subtitle into the shell meta', () => {
    render(
      <ShellProvider>
        <TitlePublisher />
        <TopbarProbe />
      </ShellProvider>,
    );
    expect(screen.getByTestId('meta')).toHaveTextContent('Settings|3 items');
  });
});

describe('useShell', () => {
  it('throws when used outside a ShellProvider', () => {
    const original = console.error;
    console.error = () => {};
    expect(() => render(<SearchProbe />)).toThrow(/useShell must be used within a ShellProvider/);
    console.error = original;
  });
});

function SlotHost() {
  const { setTopbarSlot } = useShell();
  return <div data-testid="slot" ref={setTopbarSlot} />;
}

describe('TopbarActions', () => {
  it('renders its children into the header slot once the slot has mounted', () => {
    render(
      <ShellProvider>
        <SlotHost />
        <main>
          <TopbarActions><button type="button">Sync All</button></TopbarActions>
        </main>
      </ShellProvider>,
    );
    expect(screen.getByTestId('slot')).toContainElement(screen.getByRole('button', { name: 'Sync All' }));
  });

  it('renders nothing while there is no slot', () => {
    render(
      <ShellProvider>
        <TopbarActions><button type="button">Sync All</button></TopbarActions>
      </ShellProvider>,
    );
    expect(screen.queryByRole('button', { name: 'Sync All' })).not.toBeInTheDocument();
  });
});
