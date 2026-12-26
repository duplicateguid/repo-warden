import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createRef } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { Slip, type SlipProps } from './Slip';
import { renderUnderSkin } from './skinFixture';

vi.mock('../../api/client', () => ({
  api: { getConfig: vi.fn().mockResolvedValue({}), updateConfig: vi.fn().mockResolvedValue(undefined) },
}));

const NAME = 'api-gateway';
const KIND = 'Application';

const slip = (props: Partial<SlipProps> = {}) => <Slip name={NAME} data-testid="slip" {...props} />;

beforeEach(() => localStorage.clear());

describe('Slip on paper', () => {
  it('shows a small arch, the name and kind in the interface font, then the body', () => {
    renderUnderSkin('tarot', slip({ kind: KIND, nameTitle: 'full name', sigil: NAME, children: <span>3/3</span> }));

    const root = screen.getByTestId('slip');
    expect(root).toHaveClass('arc-slip', 'arc-paper');
    expect(root).not.toHaveClass('arc-paper-card', 'arc-surface');
    expect(screen.getByTestId('slip-arch')).toContainElement(screen.getByTestId('repo-sigil'));
    expect(screen.getByText(NAME)).toHaveAttribute('title', 'full name');
    expect(screen.getByText(NAME).className).not.toMatch(/arc-card-font|italic/);
    expect(screen.getByText(KIND)).toHaveClass('uppercase');
    expect(screen.getByText('3/3')).toBeInTheDocument();
  });

  it('has no arch without art or a sigil, and takes a caption over the kind', () => {
    renderUnderSkin('tarot', slip({ kind: KIND, caption: <em>nickname</em> }));

    expect(screen.queryByTestId('slip-arch')).not.toBeInTheDocument();
    expect(screen.getByText('nickname')).toBeInTheDocument();
    expect(screen.queryByText(KIND)).not.toBeInTheDocument();
  });

  it('gives an interactive slip the card finish, a tone, a ref and its layers', async () => {
    const ref = createRef<HTMLDivElement>();
    const onClick = vi.fn();
    renderUnderSkin(
      'tarot',
      slip({ ref, interactive: true, tone: 'danger', art: <span>rune</span>, underlay: <button type="button" onClick={onClick}>run</button>, overlay: <i>fx</i> }),
    );

    const root = screen.getByTestId('slip');
    expect(ref.current).toBe(root);
    expect(root).toHaveClass('arc-paper-card', 'cursor-pointer');
    expect(root).toHaveAttribute('data-tone', 'danger');
    expect(screen.getByTestId('slip-arch')).toHaveTextContent('rune');
    expect(root.lastElementChild).toHaveTextContent('fx');
    await userEvent.click(screen.getByRole('button', { name: 'run' }));
    expect(onClick).toHaveBeenCalledOnce();
  });
});

describe('Slip on a panel', () => {
  it('is a bordered panel with art and body but no sigil', () => {
    const extra = { art: <span>rune</span>, children: <span>body</span>, underlay: <i>under</i>, overlay: <i>over</i> };
    renderUnderSkin('ledger', slip({ kind: KIND, sigil: NAME, interactive: true, ...extra }));

    const root = screen.getByTestId('slip');
    expect(root).toHaveClass('arc-slip', 'arc-surface', 'cursor-pointer');
    expect(root.className).not.toMatch(/arc-paper/);
    expect(screen.queryByTestId('repo-sigil')).not.toBeInTheDocument();
    for (const text of [NAME, KIND, 'rune', 'body', 'under', 'over']) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
  });
});
