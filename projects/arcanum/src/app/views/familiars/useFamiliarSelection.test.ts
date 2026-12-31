import { act, renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Familiar } from '../../api/client';
import { coordinator, firstAgent, LINEAGE_ROWS, loner, otherRepo, root, second } from '../../components/familiar/lineageFixture';
import { useFamiliarSelection } from './useFamiliarSelection';

interface Given {
  matching?: ReadonlyArray<Familiar>;
  urlRow?: string | null;
  group?: 'state' | 'lineage';
  allRows?: ReadonlyArray<Familiar>;
}

function setup(initial: Given = {}) {
  const writeRow = vi.fn<(id: string) => void>();
  const hook = renderHook(
    ({ matching = LINEAGE_ROWS, urlRow = null, group = 'state', allRows = LINEAGE_ROWS }: Given) =>
      useFamiliarSelection({ allRows, matching, group, urlRow, writeRow }),
    { initialProps: initial },
  );
  const selected = () => hook.result.current.selected?.id;
  return { ...hook, selected, writeRow };
}

describe('useFamiliarSelection', () => {
  it('selects the most urgent row, and writes nothing to the address', () => {
    const { selected, writeRow } = setup();
    expect(selected()).toBe(otherRepo.id);
    expect(writeRow).not.toHaveBeenCalled();
  });

  it('follows the row parameter, on arrival and when it changes', () => {
    const { selected, rerender } = setup({ urlRow: loner.id });
    expect(selected()).toBe(loner.id);
    rerender({ urlRow: second.id });
    expect(selected()).toBe(second.id);
  });

  it('keeps a chosen row, before and after the address has it', () => {
    const { selected, rerender, result, writeRow } = setup();
    act(() => result.current.select(loner));
    expect(writeRow).toHaveBeenCalledWith(loner.id);
    expect(selected()).toBe(loner.id);
    rerender({ urlRow: loner.id });
    expect(selected()).toBe(loner.id);
    act(() => result.current.select(second));
    expect(selected()).toBe(second.id);
  });

  it('waits for the rows before giving up on the address', () => {
    const { selected, rerender } = setup({ urlRow: loner.id, matching: [], allRows: [] });
    expect(selected()).toBeUndefined();
    rerender({ urlRow: loner.id });
    expect(selected()).toBe(loner.id);
  });

  it('falls back to the most urgent row when the selected one goes, and stays there', () => {
    const { selected, rerender } = setup({ urlRow: loner.id });
    rerender({ urlRow: loner.id, matching: [root, second] });
    expect(selected()).toBe(second.id);
    rerender({ urlRow: loner.id });
    expect(selected()).toBe(second.id);
  });

  it('keeps the default row when another becomes more urgent', () => {
    const { selected, rerender } = setup({ matching: [root, loner] });
    expect(selected()).toBe(loner.id);
    rerender({});
    expect(selected()).toBe(loner.id);
  });

  it('defaults to a match, though an ancestor shown for it may be selected', () => {
    const { selected, result } = setup({ group: 'lineage', matching: [firstAgent] });
    expect(selected()).toBe(firstAgent.id);
    act(() => result.current.select(root));
    expect(selected()).toBe(root.id);
  });

  it('defaults to a row over the matches when a collapse hides them all', () => {
    const { selected, result, rerender } = setup({ group: 'lineage', matching: [firstAgent] });
    act(() => result.current.toggle(coordinator));
    rerender({ group: 'lineage', matching: [firstAgent] });
    expect(selected()).toBe(coordinator.id);
  });

  it('names the parent of the selected row, and whether it is shown', () => {
    const { result, rerender } = setup({ urlRow: coordinator.id });
    expect(result.current.parent).toBe(root);
    expect(result.current.parentShown).toBe(true);
    rerender({ urlRow: coordinator.id, matching: [coordinator] });
    expect(result.current.parentShown).toBe(false);
    rerender({ urlRow: loner.id });
    expect(result.current.parent).toBeUndefined();
    expect(result.current.parentShown).toBe(false);
  });

  it('selects the row that closes over the selected one, and opens it again without moving', () => {
    const { selected, result, writeRow } = setup({ group: 'lineage', urlRow: firstAgent.id });
    act(() => result.current.toggle(root));
    expect(selected()).toBe(root.id);
    expect(writeRow).toHaveBeenCalledWith(root.id);
    expect(result.current.collapsed.size).toBe(1);
    act(() => result.current.toggle(root));
    expect(selected()).toBe(root.id);
    expect(result.current.collapsed.size).toBe(0);
  });

  it('leaves the selection alone when a collapse does not hide it', () => {
    const { selected, result, writeRow } = setup({ group: 'lineage', urlRow: loner.id });
    act(() => result.current.toggle(second));
    expect(selected()).toBe(loner.id);
    expect(writeRow).not.toHaveBeenCalled();
  });
});
