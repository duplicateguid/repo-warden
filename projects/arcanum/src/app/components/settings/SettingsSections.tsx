import { createContext, useContext, useState } from 'react';
import { FolderOpen, Monitor, Sparkles, GitPullRequest, Bell, Download, ChevronDown } from 'lucide-react';
import { TabsContent } from '@loom/ui/tabs';
import type { SecondaryNavItem } from '../../shell/SecondaryRail';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@loom/ui/collapsible';
import { searchGroup } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';

function getLocalStorageBoolean(key: string, defaultValue = true): boolean {
  try {
    const value = localStorage.getItem(key);
    return value === null ? defaultValue : value !== 'false';
  } catch {
    return defaultValue;
  }
}

function setLocalStorageBoolean(key: string, value: boolean): void {
  try {
    localStorage.setItem(key, String(value));
  } catch {
    // Ignore storage errors and keep the in-memory preference.
  }
}

export const SearchingContext = createContext(false);

/**
 * One section of Settings. While searching it is mounted whichever rail item is
 * selected, under its own heading.
 */
export function SettingsPanel({ id, className, children }: Readonly<{ id: SectionId; className: string; children: React.ReactNode }>) {
  const searching = useContext(SearchingContext);
  const title = SECTION_LABELS[id];
  return (
    <TabsContent value={id} forceMount={searching || undefined} {...searchGroup(title)} className={`flex-1 min-w-0 min-h-0 overflow-y-auto ${className}`}>
      {searching && <h2 className="mb-4 text-base font-semibold text-[var(--arc-text-primary)]">{title}</h2>}
      {children}
    </TabsContent>
  );
}

/**
 * A titled, collapsible block for the Appearance tab. Sections default to
 * collapsed to keep the tab short; each section's open/closed state is persisted
 * in localStorage under `storageKey` so it is remembered across sessions.
 */
export function CollapsibleSection({
  title,
  icon,
  storageKey,
  children,
}: Readonly<{
  title: string;
  icon?: React.ReactNode;
  storageKey: string;
  children: React.ReactNode;
}>) {
  const [open, setOpen] = useState(() => getLocalStorageBoolean(storageKey, false));
  // A search opens every section without touching the remembered state.
  const searching = useContext(SearchingContext);

  const handleOpenChange = (next: boolean) => {
    if (searching) return;
    setOpen(next);
    setLocalStorageBoolean(storageKey, next);
  };

  return (
    <Collapsible asChild open={searching || open} onOpenChange={handleOpenChange}>
    <Surface as="div" {...searchGroup(title)} className="rounded-lg p-0 border-[var(--arc-border)]/50 bg-[var(--arc-bg-surface)]/40">
      <CollapsibleTrigger className="flex w-full items-center justify-between gap-2 px-4 py-3 text-sm font-medium text-[var(--arc-text-primary)] hover:text-[var(--arc-accent-cyan)] transition-colors">
        <span className="flex items-center gap-2">
          {icon}
          {title}
        </span>
        <ChevronDown className={`w-4 h-4 shrink-0 text-[var(--arc-text-muted)] transition-transform duration-200 ${open ? 'rotate-180' : ''}`} />
      </CollapsibleTrigger>
      <CollapsibleContent className="px-4 pb-4 pt-1 space-y-4">
        {children}
      </CollapsibleContent>
    </Surface>
    </Collapsible>
  );
}

const SECTION_LABELS = {
  general: 'General',
  repositories: 'Repositories',
  appearance: 'Appearance',
  'pull-requests': 'Pull Requests',
  updates: 'Updates',
  notifications: 'Notifications',
} as const;

type SectionId = keyof typeof SECTION_LABELS;

export function getSettingsSections(): SecondaryNavItem[] {
  return [
    { id: 'general', label: SECTION_LABELS.general, icon: Monitor, accent: 'var(--arc-accent-cyan)' },
    { id: 'repositories', label: SECTION_LABELS.repositories, icon: FolderOpen, accent: 'var(--arc-accent-blue)' },
    { id: 'appearance', label: SECTION_LABELS.appearance, icon: Sparkles, accent: 'var(--arc-accent-purple)' },
    { id: 'pull-requests', label: SECTION_LABELS['pull-requests'], icon: GitPullRequest, accent: 'var(--arc-accent-cyan)' },
    { id: 'updates', label: SECTION_LABELS.updates, icon: Download, accent: 'var(--arc-accent-cyan)' },
    { id: 'notifications', label: SECTION_LABELS.notifications, icon: Bell, accent: 'var(--arc-accent-green)' },
  ];
}
