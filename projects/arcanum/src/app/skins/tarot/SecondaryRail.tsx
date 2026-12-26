/**
 * The Tarot secondary rail: each section is a strip of paper. It takes the same
 * props as the Ledger rail, and the tab behaviour still comes from Radix. The
 * strip is drawn inside the trigger, so the focus ring stays on the page in the
 * theme's ink.
 */
import { TabsList, TabsTrigger } from '@loom/ui/tabs';
import { cn } from '@loom/utils';
import type { ComponentProps, CSSProperties } from 'react';
import type { SecondaryRail as LedgerRail } from '../../shell/SecondaryRail';
import { paperClassName } from '../primitives/cardParts';

const TRIGGER_CLASS =
  'group h-auto w-full flex-none rounded-md border-0 bg-transparent p-0 data-[state=active]:bg-transparent dark:data-[state=active]:bg-transparent';

const STRIP_CLASS =
  'relative flex w-full items-center justify-center gap-2.5 overflow-hidden rounded-md px-3 py-2 font-medium text-[var(--arc-text-primary)] lg:justify-start group-data-[state=active]:translate-x-1 group-data-[state=active]:text-[var(--arc-text-primary)]';

export function SecondaryRail({ items, 'aria-label': ariaLabel }: Readonly<ComponentProps<typeof LedgerRail>>) {
  return (
    <TabsList
      aria-label={ariaLabel}
      className="flex h-auto w-14 shrink-0 flex-col items-stretch justify-start gap-1.5 overflow-y-auto rounded-none border-r border-[var(--arc-border)]/40 bg-transparent p-2 pr-3 lg:w-52"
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
            className={TRIGGER_CLASS}
          >
            {/* The accent is set on the paper, where the theme's colours are inks. */}
            <span
              data-rail-strip
              style={{ '--rail-accent': item.accent ?? 'var(--arc-accent-cyan)' } as CSSProperties}
              className={cn(paperClassName(true), 'arc-rail-strip', STRIP_CLASS)}
            >
              <span
                aria-hidden="true"
                className="absolute inset-y-0 left-0 hidden w-1 bg-[var(--rail-accent)] group-data-[state=active]:block"
              />
              <Icon className="h-4 w-4 shrink-0 group-data-[state=active]:text-[var(--rail-accent)]" />
              <span className="hidden truncate text-sm lg:inline">{item.label}</span>
            </span>
          </TabsTrigger>
        );
      })}
    </TabsList>
  );
}
