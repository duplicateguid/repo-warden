import { Eye, RotateCcw, Terminal, Sparkles, CheckCircle, Upload, AlertCircle } from 'lucide-react';
import { useAppearance } from '../context/AppearanceContext';
import { MONO_FONT } from '../lib/session-output';
import { Surface } from '../skins/primitives/Surface';
import { SampleRepoCard } from './SampleRepoCard';
import { SEARCH_SKIP } from './settingsSearch';

const CODE_SAMPLE = `export const sum = (a: number, b: number) =>
  a + b; // 0123456789 -> {}[]()<>`;

const TERMINAL_SAMPLE = `$ git status --short
 M src/app/components/AppearancePreview.tsx
?? sample.log`;

function PreviewLabel({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <p className="text-[10px] font-medium text-[var(--arc-text-muted)] uppercase tracking-wider">
      {children}
    </p>
  );
}

/** Read-only swatch of arc-token-styled buttons + status pills (UI font). */
function UiSwatch() {
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="inline-flex items-center gap-1 px-2 py-1 rounded-sm text-xs bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] border border-[var(--arc-accent-cyan)]/30">
        <RotateCcw className="w-3 h-3" /> Sync
      </span>
      <span className="inline-flex items-center gap-1 px-2 py-1 rounded-sm text-xs bg-[var(--arc-accent-purple)]/15 text-[var(--arc-accent-purple)] border border-[var(--arc-accent-purple)]/30">
        <Sparkles className="w-3 h-3" /> Fix CVEs
      </span>
      <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-sm text-[11px] bg-[var(--arc-accent-green)]/10 text-[var(--arc-accent-green)] border border-[var(--arc-accent-green)]/30">
        <CheckCircle className="w-3 h-3" /> Clean
      </span>
      <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-sm text-[11px] bg-[var(--arc-accent-cyan)]/10 text-[var(--arc-accent-cyan)] border border-[var(--arc-accent-cyan)]/30">
        <Upload className="w-3 h-3" /> 2↑
      </span>
      <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-sm text-[11px] bg-[var(--arc-accent-gold)]/10 text-[var(--arc-accent-gold)] border border-[var(--arc-accent-gold)]/30">
        <AlertCircle className="w-3 h-3" /> 3 Δ
      </span>
    </div>
  );
}

/**
 * Always-visible preview of the components most affected by appearance
 * settings, rendered as a sticky header at the top of the Appearance tab. It
 * exercises all three font groups so changes preview live:
 *  - **Interface** (`--arc-ui-font` / `--font-size`): a sample repo card + UI
 *    buttons and status pills, inherited from the document root.
 *  - **Code & Output** (`--arc-code-font` / `--arc-code-font-size`): a monospace
 *    block matching the session output pane.
 *  - **Terminal** (`terminalFontStack` / `terminalFontSize`): a terminal-style
 *    block matching the integrated emulator.
 */
export function AppearancePreview() {
  const { appearance, terminalFontStack } = useAppearance();

  return (
    <Surface as="div" className="rounded-lg border-[var(--arc-border)] bg-[var(--arc-bg-surface)]/70 p-3 space-y-3">
      <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider flex items-center gap-1.5">
        <Eye className="w-3.5 h-3.5" />
        Live Preview
      </p>
      <div {...SEARCH_SKIP} className="grid gap-3 md:grid-cols-2">
        <div className="space-y-2 min-w-0">
          <PreviewLabel>Interface</PreviewLabel>
          <SampleRepoCard />
          <UiSwatch />
        </div>
        <div className="space-y-3 min-w-0">
          <div className="space-y-1">
            <PreviewLabel>Code &amp; Output</PreviewLabel>
            <pre
              className="rounded-md border border-[var(--arc-border)] bg-[var(--arc-bg-deep)] text-[var(--arc-text-primary)] p-2.5 overflow-x-auto leading-relaxed"
              style={{ fontFamily: MONO_FONT, fontSize: 'var(--arc-code-font-size, 0.8125rem)' }}
            >
              {CODE_SAMPLE}
            </pre>
          </div>
          <div className="space-y-1">
            <PreviewLabel>Terminal</PreviewLabel>
            <pre
              className="rounded-md border border-[var(--arc-border)] bg-black/60 text-[var(--arc-raw-accent-green)] p-2.5 overflow-x-auto leading-relaxed flex items-start gap-1.5"
              style={{ fontFamily: terminalFontStack, fontSize: `${appearance.terminalFontSize}px` }}
            >
              <Terminal className="w-3.5 h-3.5 mt-0.5 shrink-0 text-[var(--arc-raw-text-muted)]" />
              <code className="whitespace-pre">{TERMINAL_SAMPLE}</code>
            </pre>
          </div>
        </div>
      </div>
    </Surface>
  );
}
