import type { ComponentType, CSSProperties } from 'react';
import { TabsList, TabsTrigger } from '@loom/ui/tabs';

export interface SecondaryNavItem {
  /** Stable id; must match the corresponding `<TabsContent value>`. */
  id: string;
  /** Visible label (also the accessible name / tooltip). */
  label: string;
  /** Row icon. */
  icon: ComponentType<{ className?: string }>;
  /** CSS color token for the active accent bar/text. Defaults to the cyan accent. */
  accent?: string;
}

interface SecondaryRailProps {
  items: SecondaryNavItem[];
  /** Accessible name for the rail (e.g. "Settings sections"). */
  'aria-label': string;
}

const TRIGGER_CLASS =
  'relative flex items-center justify-center lg:justify-start gap-2.5 w-full flex-none h-auto rounded-lg border-l-2 border-transparent data-[state=active]:border-[var(--rail-accent)] data-[state=active]:bg-[var(--arc-bg-alt)]/60 data-[state=active]:text-[var(--rail-accent)] text-[var(--arc-text-muted)] hover:bg-[var(--arc-bg-alt)]/40 hover:text-[var(--arc-text-secondary)] px-3 py-2 transition-colors';

/**
 * Flush, full-height vertical secondary navigation rail for a destination's
 * sub-sections (the second rail in the two-rail shell layout). Render it inside
 * a Radix `<Tabs orientation="vertical">` laid out as `flex flex-row`, with a
 * matching `<TabsContent>` per item to its right; the roving-tabindex,
 * arrow-key, and `aria-selected` behaviour all come from Radix.
 *
 * The active item shows a left accent bar plus a highlight pill, coloured by the
 * per-item `accent` token (defaults to the cyan accent). Labels collapse to
 * icon-only below the `lg` breakpoint so two rails don't crowd the content on
 * small screens; the label text stays in the DOM for assistive tech.
 */
export function SecondaryRail({ items, 'aria-label': ariaLabel }: Readonly<SecondaryRailProps>) {
  return (
    <TabsList
      aria-label={ariaLabel}
      className="flex flex-col items-stretch justify-start w-14 lg:w-52 shrink-0 gap-1 h-auto rounded-none bg-transparent border-r border-[var(--arc-border)]/40 p-2 pr-3 overflow-y-auto"
    >
      {items.map((item) => {
        const Icon = item.icon;
        return (
          <TabsTrigger
            key={item.id}
            value={item.id}
            title={item.label}
            aria-label={item.label}
            data-rail-item={item.id}
            style={{ '--rail-accent': item.accent ?? 'var(--arc-accent-cyan)' } as CSSProperties}
            className={TRIGGER_CLASS}
          >
            <Icon className="w-4 h-4 shrink-0" />
            <span className="text-sm truncate hidden lg:inline">{item.label}</span>
          </TabsTrigger>
        );
      })}
    </TabsList>
  );
}
