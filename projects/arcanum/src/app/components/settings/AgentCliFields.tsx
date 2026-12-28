import { Sparkles, AlertTriangle } from 'lucide-react';
import type { AgentCli, CopilotModels } from '../../api/client';
import { BLOCK_PANEL_CLASS } from '../settingsPanelClasses';
import { searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { DEFAULT_COPILOT_MODEL, AGENT_CLI_OPTIONS, buildClaudeModelOptions, buildCopilotModelOptions, isCopilotModelStale, getCopilotSourceNotice } from './settingsValues';
import type { Setter } from './useSettingsConfig';

const agentCliDescription = 'The AI coding CLI arcanum runs for agent workflows, such as the Security tab\u2019s \u201cFix CVEs\u201d. It must be installed and signed in on this machine.';

/** Picker for the agent CLI, plus the model the Claude CLI should use. */
export function AgentCliFields({
  cli,
  claudeModel,
  onCliChange,
  onClaudeModelChange,
}: Readonly<{
  cli: AgentCli;
  claudeModel: string;
  onCliChange: Setter<AgentCli>;
  onClaudeModelChange: Setter<string>;
}>) {
  return (
    <>
      <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
        <label htmlFor="settings-agent-cli" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
          <Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />
          AI CLI
        </label>
        <select
          id="settings-agent-cli"
          value={cli}
          onChange={(e) => onCliChange(e.target.value === 'copilot' ? 'copilot' : 'claude')}
          className={copilotFieldClassName}
        >
          {AGENT_CLI_OPTIONS.map((option) => (
            <option key={option.id} value={option.id}>{option.name}</option>
          ))}
        </select>
        <p className="text-xs text-[var(--arc-text-muted)]">{agentCliDescription}</p>
      </Surface>
      {cli === 'claude' && (
        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
          <label htmlFor="settings-claude-model" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
            <Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />
            Claude Model
          </label>
          <select
            id="settings-claude-model"
            value={claudeModel}
            onChange={(e) => onClaudeModelChange(e.target.value)}
            className={copilotFieldClassName}
          >
            {buildClaudeModelOptions(claudeModel).map((model) => (
              <option key={model.id} value={model.id}>{model.name}</option>
            ))}
          </select>
          <p className="text-xs text-[var(--arc-text-muted)]">
            Passed to the Claude CLI as <code>--model</code>. &ldquo;CLI default&rdquo; passes no flag and uses whatever model your Claude CLI is configured for.
          </p>
        </Surface>
      )}
    </>
  );
}

const copilotFieldClassName = 'w-full px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] text-[var(--arc-text-primary)] placeholder-[var(--arc-text-muted)] focus:outline-none focus:border-[var(--arc-accent-cyan)] focus:ring-1 focus:ring-[var(--arc-accent-cyan)]/30 transition-colors text-sm';

/**
 * Picker for the model arcanum passes to the Copilot CLI. Renders a select
 * built from the discovered models, or a free-text input when discovery
 * returned nothing so a model id can still be entered by hand.
 */
export function CopilotModelField({
  value,
  models,
  onChange,
  onCommit,
}: Readonly<{
  value: string;
  models: CopilotModels | null;
  onChange: Setter<string>;
  onCommit: Setter<string>;
}>) {
  const options = buildCopilotModelOptions(models?.models ?? [], value);
  const sourceNotice = getCopilotSourceNotice(models?.source);

  return (
    <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
      <label htmlFor="settings-copilot-fix-model" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
        <Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />
        Copilot Model
      </label>
      {options.length > 0 ? (
        <select
          id="settings-copilot-fix-model"
          value={value}
          onChange={(e) => {
            onChange(e.target.value);
            onCommit(e.target.value);
          }}
          className={copilotFieldClassName}
        >
          {options.map((model) => (
            <option key={model.id} value={model.id}>{model.name}</option>
          ))}
        </select>
      ) : (
        <input
          id="settings-copilot-fix-model"
          type="text"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onBlur={(e) => onCommit(e.target.value)}
          placeholder={DEFAULT_COPILOT_MODEL}
          className={copilotFieldClassName}
        />
      )}
      <p className="text-xs text-[var(--arc-text-muted)]">
        The AI model arcanum passes to the Copilot CLI. Only models available to your Copilot account are listed; choose &ldquo;Auto&rdquo; to let Copilot pick.
      </p>
      {isCopilotModelStale(models, value) && models ? (
        <div className="flex items-start gap-2 p-2.5 rounded-md bg-[var(--arc-accent-gold)]/10 border border-[var(--arc-accent-gold)]/20">
          <AlertTriangle className="w-4 h-4 text-[var(--arc-accent-gold)] shrink-0 mt-0.5" />
          <p className="text-xs text-[var(--arc-accent-gold)]/80">
            {`${value} is no longer available — ${models.resolved} will be used instead.`}
          </p>
        </div>
      ) : null}
      {sourceNotice ? (
        <p className="text-xs text-[var(--arc-text-muted)] italic">
          {sourceNotice}
        </p>
      ) : null}
    </Surface>
  );
}
