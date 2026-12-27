import { Package, Palette, Shield, Zap } from 'lucide-react';
import { ScrollArea } from '@loom/ui/scroll-area';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import type { Cantrip } from '../../api/client';
import { useSearchParams } from 'react-router';
import { CODEX_ASPECT_PARAM, codexAspectId, type AspectInfo, type CantripGroup, type CodexCatalogProps, type RuneInfo } from '../../views/codexTypes';
import type { SecondaryNavItem } from '../../shell/SecondaryRail';
import { ShellRail } from '../../shell/skinnedNav';
import { CantripRemove, PluginActions } from '../codexActions';

type Props = Readonly<CodexCatalogProps>;
type SectionProps<S extends CodexCatalogProps['section']> = Readonly<Extract<CodexCatalogProps, { section: S }>>;

const ROW =
  'border border-[var(--arc-border)]/50 rounded-md p-3 bg-[var(--arc-bg-alt)]/50 hover:border-[var(--arc-border)] transition-colors';
const BADGE = 'text-[10px] px-1.5 py-0.5 rounded';
const NEUTRAL = 'bg-[var(--arc-border)] text-[var(--arc-text-secondary)]';
const BLUE = 'bg-[var(--arc-accent-blue)]/15 text-[var(--arc-accent-blue)]';
const CHIP = 'text-[10px] px-1 py-0.5 rounded';
const PURPLE = 'bg-[var(--arc-accent-purple)]/15 text-[var(--arc-accent-purple)]';
const CYAN = 'bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)]';
const GREEN = 'bg-[var(--arc-accent-green)]/15 text-[var(--arc-accent-green)]';
const GOLD = 'bg-[var(--arc-accent-gold)]/15 text-[var(--arc-accent-gold)]';

const LIST = 'space-y-2 p-1';
const LIST_BOX = 'h-[500px]';
const PANE = 'flex-1 min-w-0 overflow-hidden mt-0 px-4 pt-3';

const SECTIONS: SecondaryNavItem[] = [
  { id: 'runes', label: 'Runes', icon: Package, accent: 'var(--arc-accent-cyan)' },
  { id: 'aspects', label: 'Aspects', icon: Palette, accent: 'var(--arc-accent-purple)' },
  { id: 'cantrips', label: 'Cantrips', icon: Zap, accent: 'var(--arc-accent-cyan)' },
];

const TYPE_BADGE: Record<string, string> = {
  'detail-pane': PURPLE,
  'dashboard-widget': CYAN,
  'animation-layer': GREEN,
  theme: GOLD,
};

function Summary({ description, author }: Readonly<{ description: string; author?: string }>) {
  return (
    <>
      <p className="text-xs text-[var(--arc-text-muted)] mt-0.5">{description}</p>
      {author && <p className="text-[10px] text-[var(--arc-text-muted)] mt-1">by {author}</p>}
    </>
  );
}

function RuneRow({ rune, busy, onToggle, onRemove }: Readonly<{ rune: RuneInfo } & Omit<SectionProps<'runes'>, 'section' | 'runes'>>) {
  return (
    <div className={ROW}>
      <div className="flex items-start justify-between">
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2">
            <span className="text-sm font-semibold text-[var(--arc-text-primary)]">{rune.name}</span>
            <span className={`${BADGE} ${NEUTRAL}`}>v{rune.version}</span>
            {rune.source && <span className={`${BADGE} ${BLUE}`}>{rune.source.type}</span>}
          </div>
          <Summary description={rune.shortDescription} author={rune.author} />
          {rune.subcommands && rune.subcommands.length > 0 && (
            <div className="flex flex-wrap gap-1 mt-1.5">
              {rune.subcommands.map((sub) => (
                <span key={sub} className={`${CHIP} bg-[var(--arc-bg-deep)] text-[var(--arc-text-secondary)] font-mono`}>{sub}</span>
              ))}
            </div>
          )}
        </div>
        <div className="flex items-center gap-1 ml-2 shrink-0">
          <PluginActions name={rune.name} enabled={rune.enabled} locked={rune.locked} removable={!rune.locked} busy={busy} onToggle={onToggle} onRemove={onRemove} />
        </div>
      </div>
    </div>
  );
}

function AspectRow({ aspect, busy, onToggle, onRemove }: Readonly<{ aspect: AspectInfo } & Omit<SectionProps<'aspects'>, 'section' | 'aspects'>>) {
  return (
    <div id={codexAspectId(aspect.name)} className={ROW}>
      <div className="flex items-start justify-between">
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2">
            <span className="text-sm font-semibold text-[var(--arc-text-primary)]">{aspect.name}</span>
            <span className={`${BADGE} ${NEUTRAL}`}>v{aspect.version}</span>
            <span className={`${BADGE} ${TYPE_BADGE[aspect.type] || NEUTRAL}`}>{aspect.type}</span>
            {aspect.core && <span className={`${BADGE} ${BLUE}`}>core</span>}
          </div>
          <Summary description={aspect.shortDescription} author={aspect.author} />
          {aspect.tabs && aspect.tabs.length > 0 && (
            <div className="flex flex-wrap gap-1 mt-1.5">
              {aspect.tabs.map((tab) => (
                <span key={tab.id} className={`${CHIP} bg-[var(--arc-bg-deep)] text-[var(--arc-text-secondary)]`}>{tab.label}</span>
              ))}
            </div>
          )}
        </div>
        <div className="flex items-center gap-1 ml-2 shrink-0">
          <PluginActions name={aspect.name} enabled={aspect.enabled} locked={aspect.locked} removable={!aspect.core && !aspect.bundled} busy={busy} onToggle={onToggle} onRemove={onRemove} />
        </div>
      </div>
    </div>
  );
}

function CantripChips({ cantrip }: Readonly<{ cantrip: Cantrip }>) {
  return (
    <>
      {cantrip.core && (
        <span className={`flex items-center gap-0.5 ${CHIP} ${BLUE}`}>
          <Shield className="w-2.5 h-2.5" />
          core
        </span>
      )}
      <span className={`${CHIP} ${NEUTRAL}`}>{cantrip.scope}</span>
      {cantrip.ecosystem && <span className={`${CHIP} ${GREEN}`}>{cantrip.ecosystem}</span>}
      {cantrip.trigger && cantrip.trigger !== 'manual' && <span className={`${CHIP} ${GOLD}`}>{cantrip.trigger}</span>}
      {cantrip.output === 'terminal' && <span className={`${CHIP} ${PURPLE}`}>terminal</span>}
    </>
  );
}

type CantripRowProps = Readonly<{ name: string; cantrip: Cantrip } & Pick<SectionProps<'cantrips'>, 'deleting' | 'onDelete'>>;

function CantripRow({ name, cantrip, deleting, onDelete }: CantripRowProps) {
  const surface = cantrip.core
    ? 'border-[var(--arc-border)]/30 bg-[var(--arc-bg-alt)]/30'
    : 'border-[var(--arc-border)]/50 bg-[var(--arc-bg-alt)]/50';
  return (
    <div className={`border rounded-md p-2.5 hover:border-[var(--arc-border)] transition-colors ${surface}`}>
      <div className="flex items-start justify-between">
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="text-xs font-semibold text-[var(--arc-text-primary)]">{name}</span>
            <CantripChips cantrip={cantrip} />
          </div>
          {cantrip.description && <p className="text-[11px] text-[var(--arc-text-muted)] mt-0.5">{cantrip.description}</p>}
          <p className="text-[10px] text-[var(--arc-text-secondary)] font-mono mt-1 truncate" title={cantrip.run}>{cantrip.run}</p>
        </div>
        {!cantrip.core && <CantripRemove name={name} deleting={deleting} onDelete={onDelete} />}
      </div>
    </div>
  );
}

function Group({ group, items, deleting, onDelete }: Readonly<CantripGroup & Pick<SectionProps<'cantrips'>, 'deleting' | 'onDelete'>>) {
  return (
    <div className="mb-3">
      <div className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium mb-1.5">{group}</div>
      <div className="space-y-1.5">
        {items.map(([name, cantrip]) => (
          <CantripRow key={name} name={name} cantrip={cantrip} deleting={deleting} onDelete={onDelete} />
        ))}
      </div>
    </div>
  );
}

/** One section at a time, chosen on the rail. */
function RailPage({ runes, aspects, cantrips }: Readonly<Omit<SectionProps<'page'>, 'section'>>) {
  const panes = { runes, aspects, cantrips };
  // A link to an aspect opens on its section.
  const [searchParams] = useSearchParams();
  return (
    <Tabs defaultValue={searchParams.has(CODEX_ASPECT_PARAM) ? 'aspects' : SECTIONS[0].id} orientation="vertical" className="flex-1 flex flex-row min-h-0">
      <ShellRail items={SECTIONS} aria-label="Codex sections" />
      {SECTIONS.map(({ id }) => (
        <TabsContent key={id} value={id} className={PANE}>
          {panes[id as keyof typeof panes]}
        </TabsContent>
      ))}
    </Tabs>
  );
}

/** The Ledger Codex: a rail of sections, each listed as bordered rows. */
export function CodexCatalog(props: Props) {
  switch (props.section) {
    case 'page':
      return <RailPage runes={props.runes} aspects={props.aspects} cantrips={props.cantrips} />;
    case 'runes':
      return (
        <ScrollArea className={LIST_BOX}>
          <div className={LIST}>
            {props.runes.map((rune) => (
              <RuneRow key={rune.name} rune={rune} busy={props.busy} onToggle={props.onToggle} onRemove={props.onRemove} />
            ))}
          </div>
        </ScrollArea>
      );
    case 'aspects':
      return (
        <ScrollArea className={LIST_BOX}>
          <div className={LIST}>
            {props.aspects.map((aspect) => (
              <AspectRow key={aspect.name} aspect={aspect} busy={props.busy} onToggle={props.onToggle} onRemove={props.onRemove} />
            ))}
          </div>
        </ScrollArea>
      );
    case 'cantrips':
      return (
        <>
          {props.groups.map(({ group, items }) => (
            <Group key={group} group={group} items={items} deleting={props.deleting} onDelete={props.onDelete} />
          ))}
        </>
      );
  }
}
