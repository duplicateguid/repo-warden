import { useRef, useState } from 'react';
import { describe, expect, it } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  HIDDEN_ATTR,
  SEARCH_SKIP,
  applySettingsSearch,
  normalizeQuery,
  searchGroup,
  searchable,
  useSettingsSearch,
} from './settingsSearch';

function Fixture({ query, late = false }: Readonly<{ query: string; late?: boolean }>) {
  const ref = useRef<HTMLDivElement>(null);
  const matches = useSettingsSearch(ref, query);
  return (
    <div ref={ref}>
      <output>{matches}</output>
      <div {...searchGroup('General')} data-testid="general">
        <div {...searchable()} data-testid="port">
          <label htmlFor="port">Server Port</label>
          <input id="port" />
        </div>
        <div {...searchable('hidden words')} data-testid="size">
          <p>Session Size</p>
          <p {...SEARCH_SKIP}>sample text</p>
        </div>
      </div>
      <div {...searchGroup('Updates')} data-testid="updates">
        <div {...searchGroup('Schedule')} data-testid="schedule">
          <div {...searchable()} data-testid="auto">Auto-update</div>
        </div>
        {late && <div {...searchable()} data-testid="late">Late Port</div>}
      </div>
    </div>
  );
}

const hidden = (id: string) => screen.getByTestId(id).hasAttribute(HIDDEN_ATTR);
const IDS = ['general', 'port', 'size', 'updates', 'schedule', 'auto'];
const visible = () => IDS.filter((id) => !hidden(id));

describe('normalizeQuery', () => {
  it.each([
    ['  Port ', 'port'],
    ['   ', ''],
  ])('normalises %j', (input, expected) => {
    expect(normalizeQuery(input)).toBe(expected);
  });
});

describe('useSettingsSearch', () => {
  it.each([
    { name: 'shows everything without a query', query: '', shown: IDS, count: 3 },
    { name: 'matches a label in any case', query: 'SERVER po', shown: ['general', 'port'], count: 1 },
    { name: 'matches extra text', query: 'hidden words', shown: ['general', 'size'], count: 1 },
    { name: 'matches a section title', query: 'general', shown: ['general', 'port', 'size'], count: 2 },
    { name: 'matches an outer title of a nested group', query: 'updates', shown: ['updates', 'schedule', 'auto'], count: 1 },
    { name: 'ignores skipped sample text', query: 'sample text', shown: [], count: 0 },
    { name: 'hides everything when nothing matches', query: 'zzz', shown: [], count: 0 },
  ])('$name', ({ query, shown, count }) => {
    render(<Fixture query={query} />);

    expect(visible()).toEqual(shown);
    expect(screen.getByRole('status')).toHaveTextContent(String(count));
  });

  it('shows everything again when the query is cleared, keeping typed input', async () => {
    const user = userEvent.setup();
    const { rerender } = render(<Fixture query="" />);
    await user.type(screen.getByLabelText('Server Port'), '99');

    rerender(<Fixture query="session" />);
    expect(hidden('port')).toBe(true);

    rerender(<Fixture query="" />);
    expect(visible()).toEqual(IDS);
    expect(screen.getByLabelText('Server Port')).toHaveValue('99');
  });

  it('filters settings that render after the search started', async () => {
    const { rerender } = render(<Fixture query="port" />);

    rerender(<Fixture query="port" late />);

    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('2'));
    expect(hidden('late')).toBe(false);
    expect(hidden('updates')).toBe(false);
  });

  it('does nothing until the root is mounted', () => {
    function Unmounted() {
      const ref = useRef<HTMLDivElement>(null);
      const [query] = useState('port');
      return <output>{useSettingsSearch(ref, query)}</output>;
    }
    render(<Unmounted />);

    expect(screen.getByRole('status')).toHaveTextContent('0');
  });

  it('counts matches without React', () => {
    const root = document.createElement('div');
    root.innerHTML = '<div data-setting="">Alpha</div><div data-setting="">Beta</div>';

    expect(applySettingsSearch(root, 'alp')).toBe(1);
    expect(applySettingsSearch(root, '')).toBe(2);
  });
});
