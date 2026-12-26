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

const CARD_GRID = 'grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-4 p-1 pb-3';
// Runes and aspects share one grid: their own wrappers take no box, so the cards
// flow together, and anything else in it (loading, nothing installed) takes a row.
const SHARED_GRID = `${CARD_GRID} [&>*]:col-span-full`;
const SHARED_ITEMS = 'contents';
const SLIP_GRID = 'grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-2';
const PLUGINS_TITLE = 'Runes & Aspects';
const CANTRIPS_TITLE = 'Cantrips';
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
  badges: readonly string[];
  items: ReadonlyArray<{ key: string; label: string }>;
  actions: ReactNode;
}

/** The tall card of a rune or an aspect. */
function PluginCard({ name, kind, version, description, author, badges, items, actions }: Readonly<PluginCardProps>) {
  return (
    <EntityCard name={name} nameTitle={name} kind={kind} sigil={name}>
      <Chips>
        <span className={CHIP}>v{version}</span>
        {badges.map((badge) => (
          <span key={badge} className={CHIP}>{badge}</span>
        ))}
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
      badges={rune.source ? [rune.source.type] : []}
      items={(rune.subcommands ?? []).map((sub) => ({ key: sub, label: sub }))}
      actions={<PluginActions name={rune.name} enabled={rune.enabled} locked={rune.locked} removable={!rune.locked} busy={busy} onToggle={onToggle} onRemove={onRemove} />}
    />
  );
}

function AspectCard({ aspect, busy, onToggle, onRemove }: Readonly<{ aspect: AspectInfo } & Handlers>) {
  return (
    <PluginCard
      name={aspect.name}
      kind="Aspect"
      version={aspect.version}
      description={aspect.shortDescription}
      author={aspect.author}
      badges={aspect.core ? [aspect.type, 'core'] : [aspect.type]}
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
  return (
    <div className="mb-3">
      <h3 className="mb-1.5 text-[10px] font-medium uppercase tracking-wider text-[var(--arc-text-muted)]">{group}</h3>
      <div className={SLIP_GRID}>
        {items.map(([name, cantrip]) => (
          <Slip key={name} name={name} nameTitle={name} sigil={name} tone={cantrip.confirm ? 'danger' : 'default'} caption={<CantripDetails cantrip={cantrip} />}>
            {!cantrip.core && <CantripRemove name={name} deleting={deleting} onDelete={onDelete} />}
          </Slip>
        ))}
      </div>
    </div>
  );
}

function CatalogSection({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section aria-label={title} className="min-w-0">
      <h2 className="mb-2 px-1 text-xs font-semibold uppercase tracking-wider text-[var(--arc-text-secondary)]">{title}</h2>
      {children}
    </section>
  );
}

/** Everything at once: the cards on the left, the slips on the right. */
function SinglePage({ runes, aspects, cantrips }: Readonly<Omit<SectionProps<'page'>, 'section'>>) {
  return (
    <div className="min-h-0 flex-1 overflow-y-auto px-4 py-3">
      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-2">
        <CatalogSection title={PLUGINS_TITLE}>
          <div className={SHARED_GRID}>
            {runes}
            {aspects}
          </div>
        </CatalogSection>
        <CatalogSection title={CANTRIPS_TITLE}>{cantrips}</CatalogSection>
      </div>
    </div>
  );
}

/** The Tarot Codex: one page, runes and aspects as cards, cantrips as slips. */
export function CodexCatalog(props: Props) {
  switch (props.section) {
    case 'page':
      return <SinglePage runes={props.runes} aspects={props.aspects} cantrips={props.cantrips} />;
    case 'runes':
      return (
        <div className={SHARED_ITEMS}>
          {props.runes.map((rune) => (
            <RuneCard key={rune.name} rune={rune} busy={props.busy} onToggle={props.onToggle} onRemove={props.onRemove} />
          ))}
        </div>
      );
    case 'aspects':
      return (
        <div className={SHARED_ITEMS}>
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
