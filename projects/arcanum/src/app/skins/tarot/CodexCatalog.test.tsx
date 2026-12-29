import { afterEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, screen, within } from '@testing-library/react';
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

const RUNE: RuneInfo = { name: 'git-tools', version: '1.0.0', shortDescription: 'Git helpers', enabled: true, locked: false };
const ASPECT: AspectInfo = { name: 'clusters', version: '0.1.0', shortDescription: 'Clusters', enabled: false, type: 'theme', core: false, locked: false, bundled: false };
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

  it.each([
    { label: 'an enabled', flags: { enabled: true }, words: 'Enabled' },
    { label: 'a disabled', flags: { enabled: false }, words: 'Disabled' },
    { label: 'a locked', flags: { locked: true }, words: 'Always on' },
  ])('says the state of $label rune in words', ({ flags, words }) => {
    renderTarot(<CodexCatalog section="runes" runes={[{ ...RUNE, ...flags }]} busy={null} onToggle={vi.fn()} onRemove={vi.fn()} />);
    expect(screen.getByText(words)).toBeInTheDocument();
  });

  it('draws a rune in purple and an aspect in cyan', () => {
    renderTarot(
      <>
        <CodexCatalog section="runes" runes={[RUNE]} busy={null} onToggle={vi.fn()} onRemove={vi.fn()} />
        <CodexCatalog section="aspects" aspects={[ASPECT]} busy={null} onToggle={vi.fn()} onRemove={vi.fn()} />
      </>,
    );
    const sigilOf = (name: string) => card(name)?.querySelector('[data-testid="sigil-arch"] svg');
    expect(sigilOf(RUNE.name)).toHaveClass('text-[var(--arc-accent-purple)]');
    expect(sigilOf(ASPECT.name)).toHaveClass('text-[var(--arc-accent-cyan)]');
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

  it('heads a slip with its group and scope, numbers it and shows the command it runs', () => {
    renderTarot(
      <CodexCatalog
        section="cantrips"
        deleting={null}
        onDelete={vi.fn()}
        groups={[
          { group: 'Fleet', items: [['sweep', { ...CANTRIP, scope: 'all', core: true, output: 'terminal', description: 'Sweep it' }]] },
          { group: 'Mine', items: [['prune', { ...CANTRIP, confirm: true }]] },
        ]}
      />,
    );
    const sweep = card('sweep') as HTMLElement;
    expect(within(sweep).getByText('Fleet')).toHaveClass('text-[var(--arc-accent-cyan)]');
    expect(within(sweep).getByText('all repos')).toBeInTheDocument();
    expect(within(sweep).getByText('terminal')).toBeInTheDocument();
    expect(within(sweep).getByText('Sweep it')).toBeInTheDocument();
    // The command is on the slip itself, as on Ledger: a change of skin loses no information.
    expect(within(sweep).getByText(CANTRIP.run)).toHaveClass('font-mono');
    expect(within(sweep).getByTestId('slip-arch')).toHaveTextContent('I');
    // One cantrip per row, in an open list rather than a grid of boxes.
    expect(sweep.parentElement).toHaveClass('arc-open-list', 'flex-col');
    expect(sweep.parentElement).not.toHaveClass('grid');
    expect(within(sweep).getByText('sweep')).toHaveAttribute('title', CANTRIP.run);
    const prune = card('prune') as HTMLElement;
    expect(within(prune).getByText('Mine')).toHaveClass('text-[var(--arc-accent-red)]');
    expect(within(prune).getByText('single repo')).toBeInTheDocument();
    expect(within(prune).getByText('yours')).toBeInTheDocument();
    expect(within(prune).getByTestId('slip-arch')).toHaveTextContent('II');
  });

  it('disables the cantrip being removed', () => {
    renderTarot(<CodexCatalog section="cantrips" deleting="nuke" onDelete={vi.fn()} groups={[{ group: 'General', items: [['nuke', CANTRIP]] }]} />);
    expect(screen.getByTitle('Remove')).toBeDisabled();
  });
});
