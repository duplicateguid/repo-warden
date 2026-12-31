import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { InstructionFindingKind } from '../../api/client';
import { FIXTURE_INSTRUCTIONS } from '../../skins/fixtureInstructions';
import { InstructionKindFilter as LedgerFilter } from '../../skins/ledger/InstructionKindFilter';
import { InstructionKindFilter as TarotFilter } from '../../skins/tarot/InstructionKindFilter';
import { LAZY_LOAD_WAIT } from '../../skins/lazyLoadWait';
import { KindFilter } from './KindFilter';
import { KindGlyph } from './KindGlyph';
import { INSTRUCTION_KINDS, KIND_META } from './kindMeta';

const { findings } = FIXTURE_INSTRUCTIONS;

describe.each([
  { skin: 'Tarot', Filter: TarotFilter },
  { skin: 'Ledger', Filter: LedgerFilter },
])('$skin instruction kind filter', ({ Filter }) => {
  const show = (selected: InstructionFindingKind | null = null) => {
    const onSelect = vi.fn();
    render(<Filter findings={findings} selected={selected} onSelect={onSelect} />);
    const buttons = within(screen.getByRole('group', { name: 'Filter by finding' })).getAllByRole('button');
    return { onSelect, buttons };
  };
  const names = (buttons: HTMLElement[]) => buttons.map((button) => button.getAttribute('aria-label') ?? button.textContent);

  it('offers All and every kind, with its count, none included', () => {
    const { buttons } = show();
    expect(names(buttons)).toEqual(['All 2', 'Missing 1', 'Wrong tool 0', 'Broken 1', 'Drift 0', 'Weight 0', 'Risk 0']);
    expect(buttons.map((button) => button.getAttribute('aria-pressed'))).toEqual(['true', ...Array(6).fill('false')]);
    expect(buttons[3].querySelector('[data-kind="broken"]')).not.toBeNull();
  });

  it('greys every option, with no counts, when there is nothing to read', () => {
    render(<Filter findings={[]} selected={null} onSelect={vi.fn()} unavailable />);
    const buttons = screen.getAllByRole('button');
    expect(names(buttons)).toEqual(['All –', 'Missing –', 'Wrong tool –', 'Broken –', 'Drift –', 'Weight –', 'Risk –']);
    for (const button of buttons) {
      expect(button).toBeDisabled();
      expect(button).toHaveAttribute('aria-pressed', 'false');
    }
  });

  it.each([
    { selected: null, press: 'Broken 1', want: 'broken' },
    { selected: 'broken' as InstructionFindingKind, press: 'Broken 1', want: null },
    { selected: 'broken' as InstructionFindingKind, press: 'All 2', want: null },
  ])('choosing $press with $selected chosen selects $want', ({ selected, press, want }) => {
    const { onSelect } = show(selected);
    fireEvent.click(screen.getByRole('button', { name: press }));
    expect(onSelect).toHaveBeenCalledWith(want);
  });
});

describe('KindFilter', () => {
  it('is drawn by the active skin', async () => {
    render(<KindFilter findings={findings} selected={null} onSelect={vi.fn()} />);
    expect(await screen.findByRole('group', { name: 'Filter by finding' }, LAZY_LOAD_WAIT)).toBeInTheDocument();
  });
});

describe('KindGlyph', () => {
  it.each(INSTRUCTION_KINDS)('names %s and takes its theme colour', (kind) => {
    render(<KindGlyph kind={kind} />);
    const glyph = screen.getByRole('img', { name: KIND_META[kind].label });
    expect(glyph.style.color).toBe(`var(${KIND_META[kind].colorVar})`);
    expect(glyph.children.length).toBeGreaterThan(0);
  });
});
