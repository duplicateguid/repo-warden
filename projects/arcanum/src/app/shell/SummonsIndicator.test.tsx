import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, useLocation } from 'react-router';
import { describe, expect, it } from 'vitest';
import { SUMMONS_PATH, SummonsIndicator, summonsLabel } from './SummonsIndicator';

function Where() {
  const { pathname, search } = useLocation();
  return <output>{pathname + search}</output>;
}

const show = (count: number) =>
  render(
    <MemoryRouter initialEntries={['/stats']}>
      <SummonsIndicator count={count} />
      <Where />
    </MemoryRouter>,
  );

describe('SummonsIndicator', () => {
  it.each([0, -1])('draws nothing for %i waiting sessions', (count) => {
    show(count);
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });

  it.each([
    { count: 1, name: 'Summons: 1 agent session waiting for you' },
    { count: 12, name: 'Summons: 12 agent sessions waiting for you' },
  ])('names $count waiting in words and shows the count', ({ count, name }) => {
    show(count);
    const link = screen.getByRole('link', { name });
    expect(summonsLabel(count)).toBe(name);
    expect(link).toHaveAttribute('title', name);
    expect(link).toHaveTextContent(String(count));
    // The shape is decoration here: the link's name says what it stands for.
    expect(link.querySelector('[data-state="needs-you"]')?.parentElement).toHaveAttribute('aria-hidden', 'true');
  });

  it('opens Familiars filtered to the sessions that need the user', async () => {
    show(2);
    await userEvent.click(screen.getByRole('link'));
    expect(screen.getByRole('status')).toHaveTextContent(SUMMONS_PATH);
    expect(SUMMONS_PATH).toBe('/familiars?state=needs-you&group=state');
  });
});
