import { afterEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, screen } from '@testing-library/react';
import type { Cantrip } from '../../api/client';
import type { AspectInfo, RuneInfo } from '../../views/codexTypes';
import { renderUnderSkin } from '../primitives/skinFixture';
import { CodexCatalog } from './CodexCatalog';

vi.mock('../../api/client', () => ({
  api: {
    getConfig: vi.fn().mockResolvedValue({}),
    updateConfig: vi.fn().mockResolvedValue(undefined),
  },
}));

const RUNE: RuneInfo = { name: 'git-tools', version: '1.0.0', shortDescription: 'Git helpers', enabled: true };
const ASPECT: AspectInfo = { name: 'clusters', version: '0.1.0', shortDescription: 'Clusters', enabled: false, type: 'theme' };
const CANTRIP: Cantrip = { description: '', run: 'git clean -fd', scope: 'single' };

const renderTarot = (ui: React.ReactNode) => renderUnderSkin('tarot', ui);
const card = (name: string) => screen.getByText(name).closest('.arc-entity, .arc-slip');

describe('Tarot Codex catalog', () => {
  afterEach(() => localStorage.clear());

  it.each([
    { label: 'enabled', enabled: true, title: 'Disable' },
    { label: 'disabled', enabled: false, title: 'Enable' },
  ])('toggles and removes an $label rune', ({ enabled, title }) => {
    const onToggle = vi.fn();
    const onRemove = vi.fn();
    renderTarot(<CodexCatalog section="runes" runes={[{ ...RUNE, enabled }]} busy={null} onToggle={onToggle} onRemove={onRemove} />);
    expect(card(RUNE.name)).toHaveClass('arc-paper');
    fireEvent.click(screen.getByTitle(title));
    fireEvent.click(screen.getByTitle('Remove'));
    expect(onToggle).toHaveBeenCalledWith(RUNE.name, !enabled);
    expect(onRemove).toHaveBeenCalledWith(RUNE.name);
  });

  it('shows an aspect type and core flag as chips', () => {
    renderTarot(<CodexCatalog section="aspects" aspects={[{ ...ASPECT, core: true }]} busy={null} onToggle={vi.fn()} onRemove={vi.fn()} />);
    expect(screen.getByText('Aspect')).toBeInTheDocument();
    expect(screen.getByText('theme')).toBeInTheDocument();
    expect(screen.getByText('core')).toBeInTheDocument();
  });

  it('disables the actions of the busy aspect', () => {
    renderTarot(<CodexCatalog section="aspects" aspects={[ASPECT]} busy={ASPECT.name} onToggle={vi.fn()} onRemove={vi.fn()} />);
    expect(screen.getByTitle('Enable')).toBeDisabled();
    expect(screen.getByTitle('Remove')).toBeDisabled();
  });

  it.each([
    { label: 'core', flags: { core: true } },
    { label: 'bundled', flags: { bundled: true } },
  ])('offers no removal of a $label aspect', ({ flags }) => {
    renderTarot(<CodexCatalog section="aspects" aspects={[{ ...ASPECT, ...flags }]} busy={null} onToggle={vi.fn()} onRemove={vi.fn()} />);
    expect(screen.queryByTitle('Remove')).not.toBeInTheDocument();
  });

  it('shows a lock and no actions for a locked rune', () => {
    renderTarot(<CodexCatalog section="runes" runes={[{ ...RUNE, locked: true }]} busy={null} onToggle={vi.fn()} onRemove={vi.fn()} />);
    expect(screen.getByTitle('Always enabled')).toBeInTheDocument();
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('rims cantrips that ask for confirmation in red and removes user cantrips', () => {
    const onDelete = vi.fn();
    renderTarot(
      <CodexCatalog
        section="cantrips"
        deleting={null}
        onDelete={onDelete}
        groups={[
          { group: 'Dangerous', items: [['prune', CANTRIP]] },
          { group: 'General', items: [['nuke', { ...CANTRIP, confirm: true, core: true }]] },
        ]}
      />,
    );
    expect(card('nuke')).toHaveAttribute('data-tone', 'danger');
    expect(card('prune')).toHaveAttribute('data-tone', 'default');
    expect(screen.getAllByTitle('Remove')).toHaveLength(1);
    fireEvent.click(screen.getByTitle('Remove'));
    expect(onDelete).toHaveBeenCalledWith('prune');
  });

  it('disables the cantrip being removed', () => {
    renderTarot(<CodexCatalog section="cantrips" deleting="nuke" onDelete={vi.fn()} groups={[{ group: 'General', items: [['nuke', CANTRIP]] }]} />);
    expect(screen.getByTitle('Remove')).toBeDisabled();
  });
});
