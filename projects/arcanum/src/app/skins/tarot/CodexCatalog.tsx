import type { ReactNode } from 'react';
import type { Cantrip } from '../../api/client';
import { codexAspectId, type AspectInfo, type CodexCatalogProps, type RuneInfo } from '../../views/codexTypes';
import { CantripRemove, PluginActions } from '../codexActions';
import { romanNumeral } from '../../lib/sigil';
import { CARD_FONT } from '../primitives/cardParts';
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
/** One cantrip per row; `arc-open-list` draws the slips without a box each. */
const SLIP_LIST = 'arc-open-list flex flex-col';
// Inside the arch the theme's own colours apply: a rune is drawn in purple, an aspect in cyan.
const RUNE_SIGIL = 'text-[var(--arc-accent-purple)]';
const ASPECT_SIGIL = 'text-[var(--arc-accent-cyan)]';
const PLUGINS_TITLE = 'Runes & Aspects';
const CANTRIPS_TITLE = 'Cantrips';
// Outlined, not filled: the ink of a filled chip would be lost in the paper's border colour.
const CHIP = 'rounded border border-[var(--arc-border)] px-1.5 py-0.5 text-[11px] leading-tight text-[var(--arc-text-primary)]';

function Chips({ children }: Readonly<{ children: ReactNode }>) {
  return <div className="flex flex-wrap items-center justify-center gap-1">{children}</div>;
}

interface PluginCardProps {
  id?: string;
  name: string;
  kind: string;
  sigilClassName: string;
  version: string;
  description: string;
  author?: string;
  badges: readonly string[];
  items: ReadonlyArray<{ key: string; label: string }>;
  actions: ReactNode;
}

/** The tall card of a rune or an aspect. */
function PluginCard({ id, name, kind, sigilClassName, version, description, author, badges, items, actions }: Readonly<PluginCardProps>) {
  const facts = [`v${version}`, ...badges, ...(author ? [`by ${author}`] : [])];
  return (
    <EntityCard id={id} name={name} nameTitle={name} kind={kind} sigil={name} sigilClassName={sigilClassName}>
      <p className="text-[13px] leading-snug text-[var(--arc-text-primary)]">{description}</p>
      <p className="flex flex-wrap justify-center gap-x-1 text-[11px] text-[var(--arc-text-muted)]">
        {facts.map((fact, index) => (
          <span key={fact}>{index > 0 && <span aria-hidden="true">· </span>}<span>{fact}</span></span>
        ))}
      </p>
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
      sigilClassName={RUNE_SIGIL}
      version={rune.version}
      description={rune.shortDescription}
      author={rune.author}
      badges={rune.source ? [rune.source.type] : []}
      items={(rune.subcommands ?? []).map((sub) => ({ key: sub, label: sub }))}
      actions={<PluginActions name={rune.name} enabled={rune.enabled} locked={rune.locked} removable={!rune.locked} busy={busy} labelled onToggle={onToggle} onRemove={onRemove} />}
    />
  );
}

function AspectCard({ aspect, busy, onToggle, onRemove }: Readonly<{ aspect: AspectInfo } & Handlers>) {
  return (
    <PluginCard
      id={codexAspectId(aspect.name)}
      name={aspect.name}
      kind="Aspect"
      sigilClassName={ASPECT_SIGIL}
      version={aspect.version}
      description={aspect.shortDescription}
      author={aspect.author}
      badges={aspect.core ? [aspect.type, 'core'] : [aspect.type]}
      items={(aspect.tabs ?? []).map((tab) => ({ key: tab.id, label: tab.label }))}
      actions={<PluginActions name={aspect.name} enabled={aspect.enabled} locked={aspect.locked} removable={!aspect.core && !aspect.bundled} busy={busy} labelled onToggle={onToggle} onRemove={onRemove} />}
    />
  );
}

const SCOPES: Record<string, string> = { single: 'single repo', all: 'all repos' };
const NUMERAL = `${CARD_FONT} text-sm text-[var(--arc-accent-gold)]`;
const SLIP_NAME = 'font-mono text-[13px] font-medium';

/** The line over a cantrip's name: its group at the left, what it runs on at the right. */
function CantripEyebrow({ group, cantrip }: Readonly<{ group: string; cantrip: Cantrip }>) {
  const ink = cantrip.confirm ? 'text-[var(--arc-accent-red)]' : 'text-[var(--arc-accent-cyan)]';
  const facts = [SCOPES[cantrip.scope] ?? cantrip.scope, cantrip.ecosystem, cantrip.trigger !== 'manual' && cantrip.trigger, cantrip.output === 'terminal' && 'terminal', !cantrip.core && 'yours']
    .filter((fact): fact is string => Boolean(fact));
  return (
    <p className="mb-0.5 flex items-baseline justify-between gap-2 text-xs">
      <span className={`shrink-0 font-semibold ${ink}`}>{group}</span>
      <span className="flex min-w-0 gap-1 overflow-hidden whitespace-nowrap text-[var(--arc-text-muted)]">
        {facts.map((fact, index) => (
          <span key={fact} className="contents">{index > 0 && <span aria-hidden="true">·</span>}<span>{fact}</span></span>
        ))}
      </span>
    </p>
  );
}

/** Under a cantrip's name: what it does, then the command it runs, as Ledger shows it. */
function CantripCaption({ cantrip }: Readonly<{ cantrip: Cantrip }>) {
  return (
    <>
      {cantrip.description && <p className="mt-0.5 text-[12.5px] leading-snug text-[var(--arc-text-primary)]">{cantrip.description}</p>}
      <p className="mt-1 truncate font-mono text-[11.5px] text-[var(--arc-text-secondary)]" title={cantrip.run}>{cantrip.run}</p>
    </>
  );
}

type SlipsProps = Readonly<Pick<SectionProps<'cantrips'>, 'groups' | 'deleting' | 'onDelete'>>;

/** Every cantrip in one grid, numbered through; each slip names its own group. */
function CantripSlips({ groups, deleting, onDelete }: SlipsProps) {
  const slips = groups.flatMap(({ group, items }) => items.map(([name, cantrip]) => ({ group, name, cantrip })));
  return (
    <div className={SLIP_LIST}>
      {slips.map(({ group, name, cantrip }, index) => (
        <Slip
          key={name}
          name={name}
          nameTitle={cantrip.run}
          nameClassName={SLIP_NAME}
          art={<span className={NUMERAL}>{romanNumeral(index + 1)}</span>}
          tone={cantrip.confirm ? 'danger' : 'default'}
          eyebrow={<CantripEyebrow group={group} cantrip={cantrip} />}
          caption={<CantripCaption cantrip={cantrip} />}
        >
          {!cantrip.core && <CantripRemove name={name} deleting={deleting} onDelete={onDelete} />}
        </Slip>
      ))}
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
          <CantripSlips groups={props.groups} deleting={props.deleting} onDelete={props.onDelete} />
        </div>
      );
  }
}
