import { Loader2 } from 'lucide-react';

/** Shown while a Codex section, or the skin's layout for it, is loading. */
export const LOADING = (
  <div className="flex items-center justify-center py-12">
    <Loader2 className="w-5 h-5 animate-spin text-[var(--arc-accent-cyan)]" />
  </div>
);
