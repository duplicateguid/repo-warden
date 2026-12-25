import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { TerminalSearch, highlightMatches } from './TerminalSearch';

const texts = ['Deploy completed', 'deploy failed', 'No match here', 'Redeploy DEPLOY now'];

function renderSearch() {
  const onNavigate = vi.fn();
  const onClose = vi.fn();
  const user = userEvent.setup();

  render(<TerminalSearch texts={texts} onNavigate={onNavigate} onClose={onClose} />);

  return {
    input: screen.getByPlaceholderText('Search output...'),
    nextButton: screen.getByTitle('Next match (Enter)'),
    previousButton: screen.getByTitle('Previous match (Shift+Enter)'),
    caseButton: screen.getByTitle('Case sensitive'),
    closeButton: screen.getByTitle('Close (Escape)'),
    onClose,
    onNavigate,
    user,
  };
}

describe('TerminalSearch component', () => {
  it('focuses the search input and navigates to the first match while typing a query', async () => {
    const { input, onNavigate, user } = renderSearch();

    expect(input).toHaveFocus();

    await user.type(input, 'deploy');

    expect(input).toHaveValue('deploy');
    expect(await screen.findByText('1/3')).toBeInTheDocument();
    await waitFor(() => expect(onNavigate).toHaveBeenLastCalledWith(0));
  });

  it('cycles next and previous matches with wrap-around from buttons', async () => {
    const { input, nextButton, previousButton, onNavigate, user } = renderSearch();

    await user.type(input, 'deploy');
    await screen.findByText('1/3');
    onNavigate.mockClear();

    await user.click(nextButton);
    expect(screen.getByText('2/3')).toBeInTheDocument();
    expect(onNavigate).toHaveBeenLastCalledWith(1);

    await user.click(nextButton);
    expect(screen.getByText('3/3')).toBeInTheDocument();
    expect(onNavigate).toHaveBeenLastCalledWith(3);

    await user.click(nextButton);
    expect(screen.getByText('1/3')).toBeInTheDocument();
    expect(onNavigate).toHaveBeenLastCalledWith(0);

    await user.click(previousButton);
    expect(screen.getByText('3/3')).toBeInTheDocument();
    expect(onNavigate).toHaveBeenLastCalledWith(3);
  });

  it('navigates with Enter and Shift+Enter keyboard shortcuts', async () => {
    const { input, onNavigate, user } = renderSearch();

    await user.type(input, 'deploy');
    await screen.findByText('1/3');
    onNavigate.mockClear();

    await user.keyboard('{Enter}');
    expect(screen.getByText('2/3')).toBeInTheDocument();
    expect(onNavigate).toHaveBeenLastCalledWith(1);

    await user.keyboard('{Shift>}{Enter}{/Shift}');
    expect(screen.getByText('1/3')).toBeInTheDocument();
    expect(onNavigate).toHaveBeenLastCalledWith(0);
  });

  it('updates matches when case sensitivity is toggled', async () => {
    const { input, caseButton, onNavigate, user } = renderSearch();

    await user.type(input, 'Deploy');
    expect(await screen.findByText('1/3')).toBeInTheDocument();
    await waitFor(() => expect(onNavigate).toHaveBeenLastCalledWith(0));
    onNavigate.mockClear();

    await user.click(caseButton);

    expect(screen.getByText('1/1')).toBeInTheDocument();
    expect(onNavigate).toHaveBeenCalledWith(0);
    expect(caseButton).toHaveClass('text-[var(--arc-accent-cyan)]');
  });

  it('clears matches for an empty query and handles no-match navigation safely', async () => {
    const { input, nextButton, previousButton, onNavigate, user } = renderSearch();

    await user.type(input, 'zzz');
    expect(await screen.findByText('No matches')).toBeInTheDocument();
    expect(onNavigate).not.toHaveBeenCalled();

    await user.click(nextButton);
    await user.click(previousButton);
    expect(onNavigate).not.toHaveBeenCalled();

    await user.clear(input);

    expect(input).toHaveValue('');
    expect(screen.queryByText('No matches')).not.toBeInTheDocument();
    expect(screen.queryByText(/\d+\/\d+/)).not.toBeInTheDocument();
  });

  it('calls onClose from the close button and Escape key', async () => {
    const { input, closeButton, onClose, user } = renderSearch();

    await user.click(closeButton);
    expect(onClose).toHaveBeenCalledTimes(1);

    await user.click(input);
    await user.keyboard('{Escape}');

    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it('reuses the highlight regex and escapes special search characters', () => {
    const first = highlightMatches('<span>a+b a-b</span>', 'a+b', false);
    const second = highlightMatches('<span>A+B a+b</span>', 'a+b', false);

    expect(first).toBe('<span><mark class="bg-[var(--arc-accent-gold)]/30 text-inherit rounded-sm">a+b</mark> a-b</span>');
    expect(second).toBe('<span><mark class="bg-[var(--arc-accent-gold)]/30 text-inherit rounded-sm">A+B</mark> <mark class="bg-[var(--arc-accent-gold)]/30 text-inherit rounded-sm">a+b</mark></span>');
  });
});
