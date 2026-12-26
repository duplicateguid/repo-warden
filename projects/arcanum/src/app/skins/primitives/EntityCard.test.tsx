import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createRef } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { EntityCard, type EntityCardProps } from './EntityCard';
import { renderUnderSkin } from './skinFixture';

vi.mock('../../api/client', () => ({
  api: { getConfig: vi.fn().mockResolvedValue({}), updateConfig: vi.fn().mockResolvedValue(undefined) },
}));

const NAME = 'prod-cluster';
const KIND = 'Active cluster';
const CARD_FONT_CLASS = 'font-[family-name:var(--arc-card-font)]';
const DANGER = 'danger';

const card = (props: Partial<EntityCardProps> = {}) => <EntityCard name={NAME} data-testid="card" {...props} />;

beforeEach(() => localStorage.clear());

describe('EntityCard on paper', () => {
  it('frames the name, kind, numerals, sigil and body', () => {
    renderUnderSkin('tarot', card({ kind: KIND, nameTitle: 'the path', numeral: 'IV', sigil: NAME, children: <span>3 nodes</span> }));

    const root = screen.getByTestId('card');
    expect(root).toHaveClass('arc-entity', 'arc-paper');
    expect(root).not.toHaveClass('arc-paper-card', 'arc-surface', 'cursor-pointer');
    expect(root).toHaveAttribute('data-tone', 'default');
    expect(screen.getAllByTestId('frame-corner')).toHaveLength(4);
    expect(screen.getAllByText('IV')).toHaveLength(2);
    expect(screen.getByRole('heading', { name: NAME })).toHaveAttribute('title', 'the path');
    expect(screen.getByTestId('sigil-arch')).toContainElement(screen.getByTestId('repo-sigil'));
    expect(screen.getByText('3 nodes')).toBeInTheDocument();
  });

  it('draws the card font on the name and numerals but not the plain uppercase kind line', () => {
    renderUnderSkin('tarot', card({ kind: KIND, numeral: 'I' }));

    expect(screen.getByRole('heading').parentElement).toHaveClass(CARD_FONT_CLASS);
    expect(screen.getAllByText('I')[0].parentElement).toHaveClass(CARD_FONT_CLASS);
    const kind = screen.getByText(KIND);
    expect(kind).toHaveClass('uppercase', 'font-[family-name:var(--arc-ui-font)]');
    expect(kind.className).not.toMatch(/italic/);
  });

  it('shows art in the arch instead of a sigil', () => {
    renderUnderSkin('tarot', card({ sigil: NAME, art: <span>chart</span> }));

    expect(screen.getByTestId('sigil-arch')).toHaveTextContent('chart');
    expect(screen.queryByTestId('repo-sigil')).not.toBeInTheDocument();
  });

  it('leaves out the arch, numeral row, kind and divider it has nothing for', () => {
    renderUnderSkin('tarot', card());

    expect(screen.queryByTestId('sigil-arch')).not.toBeInTheDocument();
    expect(screen.getByRole('heading').parentElement?.previousElementSibling?.tagName).toBe('svg');
    expect(screen.getByRole('heading').parentElement?.nextElementSibling).toBeNull();
  });

  it('puts the corner and mark in the numeral row, and replaces the kind with the caption', () => {
    renderUnderSkin('tarot', card({ kind: KIND, caption: <em>nickname</em>, corner: <b>grip</b>, mark: <b>star</b> }));

    expect(screen.getByText('grip').parentElement).toContainElement(screen.getByText('star'));
    expect(screen.getByText('nickname')).toBeInTheDocument();
    expect(screen.queryByText(KIND)).not.toBeInTheDocument();
  });

  it('gives an interactive card the card finish and passes props and the ref through', async () => {
    const ref = createRef<HTMLDivElement>();
    const onClick = vi.fn();
    renderUnderSkin(
      'tarot',
      card({ ref, interactive: true, tone: DANGER, className: 'min-h-0', underlay: <button type="button" onClick={onClick}>open</button>, overlay: <i>frost</i> }),
    );

    const root = screen.getByTestId('card');
    expect(ref.current).toBe(root);
    expect(root).toHaveClass('arc-paper-card', 'cursor-pointer', 'min-h-0');
    expect(root).not.toHaveClass('min-h-[23rem]');
    expect(root).toHaveAttribute('data-tone', DANGER);
    expect(root.lastElementChild).toHaveTextContent('frost');
    await userEvent.click(screen.getByRole('button', { name: 'open' }));
    expect(onClick).toHaveBeenCalledOnce();
  });

  it('can be forced onto paper under a panel skin', () => {
    renderUnderSkin('ledger', card({ paper: true }));

    expect(screen.getByTestId('card')).toHaveClass('arc-paper');
  });
});

describe('EntityCard on a panel', () => {
  it('is a bordered panel without paper, frame, numerals or sigil', () => {
    renderUnderSkin('ledger', card({ kind: KIND, numeral: 'IV', sigil: NAME, interactive: true, tone: DANGER, children: <span>body</span> }));

    const root = screen.getByTestId('card');
    expect(root).toHaveClass('arc-entity', 'arc-surface', 'cursor-pointer');
    expect(root.className).not.toMatch(/arc-paper/);
    expect(root).toHaveAttribute('data-tone', DANGER);
    expect(screen.queryByTestId('frame-corner')).not.toBeInTheDocument();
    expect(screen.queryByTestId('repo-sigil')).not.toBeInTheDocument();
    expect(screen.queryByText('IV')).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: NAME })).toBeInTheDocument();
    expect(screen.getByText(KIND)).toBeInTheDocument();
    expect(screen.getByText('body')).toBeInTheDocument();
  });

  it('keeps art, corner, mark, underlay and overlay', () => {
    const slots = { art: <span>chart</span>, corner: <b>grip</b>, mark: <b>star</b>, underlay: <i>under</i>, overlay: <i>over</i> };
    renderUnderSkin('ledger', card(slots));

    for (const text of ['chart', 'grip', 'star', 'under', 'over']) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
  });
});

describe('EntityCard without a provider', () => {
  it('follows the default skin', () => {
    render(card());
    expect(screen.getByTestId('card')).toHaveClass('arc-paper');
  });
});
