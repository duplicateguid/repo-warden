/**
 * The props of a Familiars presenter for tests: the fixture's rows, spies for
 * what is called back, a narrow page and nothing collapsed or selected.
 */
import { vi } from 'vitest';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import type { FamiliarActions } from '../../views/familiars/useFamiliarActions';
import type { FamiliarListProps } from '../../views/useFamiliars';

export function spyActions(): FamiliarActions {
  return {
    onOpenTerminal: vi.fn(),
    onOpenSession: vi.fn(),
    onOpen: vi.fn(),
    onCopyPath: vi.fn(),
    onRemove: vi.fn(),
    onRemoveMany: vi.fn(),
    onPrune: vi.fn(),
  };
}

export function listProps(over: Partial<FamiliarListProps> = {}): FamiliarListProps {
  const { rows, unattached } = FIXTURE_FAMILIARS;
  return {
    rows,
    unattached,
    allRows: [...rows, ...unattached],
    groupBy: 'state',
    totalCount: rows.length + unattached.length,
    available: true,
    loading: false,
    error: '',
    onRetry: vi.fn(),
    actions: spyActions(),
    onSelect: vi.fn(),
    onToggleMark: vi.fn(),
    onMarkRange: vi.fn(),
    collapsed: new Set<string>(),
    onToggleCollapsed: vi.fn(),
    wide: false,
    ...over,
  };
}
