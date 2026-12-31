import { TabsList, TabsTrigger } from '@loom/ui/tabs';
import { FAMILIARS_TABS, type FamiliarsTab } from '../../components/familiar/familiarsLink';

const TAB_LABELS: Record<FamiliarsTab, string> = { sessions: 'Sessions', instructions: 'Instructions/rules' };

/** An underlined tab on the page itself: it clears the primitive's filled pill, in dark themes too. */
const TRIGGER_CLASS =
  'h-9 flex-none rounded-none border-0 border-b-2 border-transparent bg-transparent px-1 text-[var(--arc-text-secondary)] dark:text-[var(--arc-text-secondary)] ' +
  'hover:text-[var(--arc-text-primary)] data-[state=active]:border-[var(--arc-accent-cyan)] dark:data-[state=active]:border-[var(--arc-accent-cyan)] ' +
  'data-[state=active]:bg-transparent dark:data-[state=active]:bg-transparent data-[state=active]:text-[var(--arc-text-primary)] dark:data-[state=active]:text-[var(--arc-text-primary)]';

/** How many entries each tab has. A tab that is left out, not loaded yet for one, shows no count. */
export type FamiliarsTabCounts = Partial<Record<FamiliarsTab, number>>;

/** The tabs of the Familiars page, to render inside its `<Tabs>`. */
export function FamiliarsTabList({ counts }: Readonly<{ counts: FamiliarsTabCounts }>) {
  return (
    <TabsList
      aria-label="Familiars sections"
      className="h-auto w-full shrink-0 justify-start gap-5 rounded-none border-b border-[var(--arc-border)] bg-transparent px-4 py-0"
    >
      {FAMILIARS_TABS.map((tab) => (
        <TabsTrigger key={tab} value={tab} className={TRIGGER_CLASS}>
          {TAB_LABELS[tab]}
          {counts[tab] !== undefined && (
            <>
              {' '}
              <span className="text-xs tabular-nums text-[var(--arc-text-secondary)]">{counts[tab]}</span>
            </>
          )}
        </TabsTrigger>
      ))}
    </TabsList>
  );
}
