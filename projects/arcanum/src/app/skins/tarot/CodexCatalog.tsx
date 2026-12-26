import { Shield } from 'lucide-react';
import type { ReactNode } from 'react';
import type { Cantrip } from '../../api/client';
import type { AspectInfo, CantripGroup, CodexCatalogProps, RuneInfo } from '../../views/codexTypes';
import { CantripRemove, PluginActions } from '../codexActions';
import { EntityCard } from '../primitives/EntityCard';
import { Slip } from '../primitives/Slip';

type Props = Readonly<CodexCatalogProps>;
type SectionProps<S extends CodexCatalogProps['section']> = Readonly<Extract<CodexCatalogProps, { section: S }>>;
type Handlers = Pick<SectionProps<'runes'>, 'busy' | 'onToggle' | 'onRemove'>;

/** The cantrip group whose members destroy work; its slips get the red rim. */
const DANGEROUS_GROUP = 'Dangerous';
const CARD_GRID = 'grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-4 p-1 pb-3';
// Outlined, not filled: the ink of a filled chip would be lost in the paper's border colour.
const CHIP = 'rounded border border-[var(--arc-border)] px-1 py-0.5 text-[10px] leading-none text-[var(--arc-text-primary)]';

function Chips({ children }: Readonly<{ children: ReactNode }>) {
  return <div className="flex flex-wrap items-center justify-center gap-1">{children}</div>;
}

interface PluginCardProps {
  name: string;
  kind: string;
  version: string;
  description: string;
  author?: string;
  badge?: string;
  items: ReadonlyArray<{ key: string; label: string }>;
  actions: ReactNode;
}

/** The tall card of a rune or an aspect. */
function PluginCard({ name, kind, version, description, author, badge, items, actions }: Readonly<PluginCardProps>) {
  return (
    <EntityCard name={name} nameTitle={name} kind={kind} sigil={name}>
      <Chips>
        <span className={CHIP}>v{version}</span>
        {badge && <span className={CHIP}>{badge}</span>}
      </Chips>
      <p className="text-xs text-[var(--arc-text-muted)]">{description}</p>
      {author && <p className="text-[10px] text-[var(--arc-text-muted)]">by {author}</p>}
      {items.length > 0 && (
        <Chips>
          {items.map((item) => (
            <span key={item.key} className={CHIP}>{item.label}</span>
          ))}
        </Chips>
      )}
      <div className="mt-auto flex items-center justify-center gap-1">{actions}</div>
    </EntityCard>
  );
}

function RuneCard({ rune, busy, onToggle, onRemove }: Readonly<{ rune: RuneInfo } & Handlers>) {
  return (
    <PluginCard
      name={rune.name}
      kind="Rune"
      version={rune.version}
      description={rune.shortDescription}
      author={rune.author}
      badge={rune.source?.type}
      items={(rune.subcommands ?? []).map((sub) => ({ key: sub, label: sub }))}
      actions={<PluginActions name={rune.name} enabled={rune.enabled} locked={rune.locked} removable={!rune.locked} busy={busy} onToggle={onToggle} onRemove={onRemove} />}
    />
  );
}

function AspectCard({ aspect, busy, onToggle, onRemove }: Readonly<{ aspect: AspectInfo } & Handlers>) {
  return (
    <PluginCard
      name={aspect.name}
      kind={aspect.type}
      version={aspect.version}
      description={aspect.shortDescription}
      author={aspect.author}
      badge={aspect.core ? 'core' : undefined}
      items={(aspect.tabs ?? []).map((tab) => ({ key: tab.id, label: tab.label }))}
      actions={<PluginActions name={aspect.name} enabled={aspect.enabled} locked={aspect.locked} removable={!aspect.core && !aspect.bundled} busy={busy} onToggle={onToggle} onRemove={onRemove} />}
    />
  );
}

function CantripDetails({ cantrip }: Readonly<{ cantrip: Cantrip }>) {
  return (
    <>
      <div className="mt-0.5 flex flex-wrap items-center gap-1">
        {cantrip.core && (
          <span className={`flex items-center gap-0.5 ${CHIP}`}>
            <Shield className="h-2.5 w-2.5" />
            core
          </span>
        )}
        <span className={CHIP}>{cantrip.scope}</span>
        {cantrip.ecosystem && <span className={CHIP}>{cantrip.ecosystem}</span>}
        {cantrip.trigger && cantrip.trigger !== 'manual' && <span className={CHIP}>{cantrip.trigger}</span>}
        {cantrip.output === 'terminal' && <span className={CHIP}>terminal</span>}
      </div>
      {cantrip.description && <p className="mt-0.5 text-[11px] text-[var(--arc-text-muted)]">{cantrip.description}</p>}
      <p className="mt-1 truncate font-mono text-[10px] text-[var(--arc-text-secondary)]" title={cantrip.run}>{cantrip.run}</p>
    </>
  );
}

type GroupProps = Readonly<CantripGroup & Pick<SectionProps<'cantrips'>, 'deleting' | 'onDelete'>>;

function Group({ group, items, deleting, onDelete }: GroupProps) {
  const tone = group === DANGEROUS_GROUP ? 'danger' : 'default';
  return (
    <div className="mb-3">
      <h3 className="mb-1.5 text-[10px] font-medium uppercase tracking-wider text-[var(--arc-text-muted)]">{group}</h3>
      <div className="grid grid-cols-1 gap-2 xl:grid-cols-2">
        {items.map(([name, cantrip]) => (
          <Slip key={name} name={name} nameTitle={name} sigil={name} tone={tone} caption={<CantripDetails cantrip={cantrip} />}>
            {!cantrip.core && <CantripRemove name={name} deleting={deleting} onDelete={onDelete} />}
          </Slip>
        ))}
      </div>
    </div>
  );
}

/** The Tarot Codex listing: runes and aspects as cards, cantrips as slips. */
export function CodexCatalog(props: Props) {
  switch (props.section) {
    case 'runes':
      return (
        <div className={CARD_GRID}>
          {props.runes.map((rune) => (
            <RuneCard key={rune.name} rune={rune} busy={props.busy} onToggle={props.onToggle} onRemove={props.onRemove} />
          ))}
        </div>
      );
    case 'aspects':
      return (
        <div className={CARD_GRID}>
          {props.aspects.map((aspect) => (
            <AspectCard key={aspect.name} aspect={aspect} busy={props.busy} onToggle={props.onToggle} onRemove={props.onRemove} />
          ))}
        </div>
      );
    case 'cantrips':
      return (
        <div className="p-1">
          {props.groups.map(({ group, items }) => (
            <Group key={group} group={group} items={items} deleting={props.deleting} onDelete={props.onDelete} />
          ))}
        </div>
      );
  }
}
