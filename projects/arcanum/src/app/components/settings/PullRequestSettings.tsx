import { Clock } from 'lucide-react';
import { Input } from '@loom/ui/input';
import { Label } from '@loom/ui/label';
import type { PRDisplayFields, PRLayout } from '../../api/client';
import { BLOCK_PANEL_CLASS } from '../settingsPanelClasses';
import { searchGroup, searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { useSkin } from '../../skins/useSkin';
import { SettingsPanel } from './SettingsSections';
import { SegmentedControl } from './SegmentedControl';
import { PRFieldToggle } from './PRFieldToggle';
import { PR_LAYOUT_OPTIONS, PRLayoutPreview } from './PRLayoutPreview';
import type { SaveConfig, Setter } from './useSettingsConfig';

const DISPLAY_FIELDS_TITLE = 'Display Fields';
const PANE_BEHAVIOUR_TITLE = 'Pane Behaviour';

function getDisplayFieldsDescription(ownPullRequestList: boolean): string {
  const description = 'PR number is always shown. Toggle optional fields below';
  return ownPullRequestList ? `${description}.` : `${description}; the preview above updates as you change them.`;
}

function getPaneBehaviourDescription(ownPullRequestList: boolean): string {
  const description = 'How the Pull Requests list refreshes';
  return ownPullRequestList ? `${description}.` : `${description} and how much of each PR it shows.`;
}

function getPRLayoutDescription(layout: PRLayout): string {
  return PR_LAYOUT_OPTIONS.find((option) => option.value === layout)?.description ?? '';
}

function clampPRCacheTTLInput(value: string): number {
  return Math.max(5, Math.min(1440, Number(value) || 120));
}

/** The Pull Requests tab: list layout, display fields and pane behaviour. */
export function PullRequestSettings({
  saveConfig,
  prDisplay,
  setPrDisplay,
  prLayout,
  setPrLayout,
  prCacheTTL,
  setPrCacheTTL,
  prExpanded,
  setPrExpanded,
}: Readonly<{
  saveConfig: SaveConfig;
  prDisplay: PRDisplayFields;
  setPrDisplay: Setter<PRDisplayFields>;
  prLayout: PRLayout;
  setPrLayout: Setter<PRLayout>;
  prCacheTTL: number;
  setPrCacheTTL: Setter<number>;
  prExpanded: boolean;
  setPrExpanded: Setter<boolean>;
}>) {
  const skin = useSkin();

  const handlePRFieldToggle = (key: keyof PRDisplayFields, value: boolean) => {
    const updated = { ...prDisplay, [key]: value };
    setPrDisplay(updated);
    void saveConfig({ pr_display: updated });
  };

  return (
    <SettingsPanel id="pull-requests" className="px-6 py-5 space-y-6">
      {!skin.ownPullRequestList && (
        <section {...searchable()} className="space-y-4">
          <div className="space-y-1">
            <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">List Layout</h3>
            <p className="text-xs text-[var(--arc-text-muted)]">Choose how pull requests are arranged in the list. Display field toggles below apply to every layout.</p>
          </div>
          <SegmentedControl
            ariaLabel="Pull request list layout"
            value={prLayout}
            options={PR_LAYOUT_OPTIONS.map(({ value, label }) => ({ value, label }))}
            onChange={(value) => {
              setPrLayout(value);
              void saveConfig({ pr_layout: value });
            }}
          />
          <p className="text-xs text-[var(--arc-text-muted)]">
            {getPRLayoutDescription(prLayout)}
          </p>
          <PRLayoutPreview layout={prLayout} fields={prDisplay} expanded={prExpanded} />
        </section>
      )}

      <section {...searchGroup(DISPLAY_FIELDS_TITLE)} className="space-y-4">
        <div className="space-y-1">
          <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">{DISPLAY_FIELDS_TITLE}</h3>
          <p className="text-xs text-[var(--arc-text-muted)]">{getDisplayFieldsDescription(skin.ownPullRequestList)}</p>
        </div>
        <div className="space-y-3">
          <PRFieldToggle
            label="Review Decision"
            description="Approved, Changes Requested, or Review Required"
            checked={prDisplay.review_decision}
            onChange={(v) => handlePRFieldToggle('review_decision', v)}
            color="var(--arc-accent-green)"
          />
          <PRFieldToggle
            label="CI Status"
            description="Pass, fail, or pending indicator dot"
            checked={prDisplay.ci_status}
            onChange={(v) => handlePRFieldToggle('ci_status', v)}
            color="var(--arc-accent-cyan)"
          />
          <PRFieldToggle
            label="Diff Stats"
            description="Lines added and removed (+42 −18)"
            checked={prDisplay.diff_stats}
            onChange={(v) => handlePRFieldToggle('diff_stats', v)}
            color="var(--arc-accent-blue)"
          />
          <PRFieldToggle
            label="Age"
            description="Time since the PR was opened (3d ago)"
            checked={prDisplay.age}
            onChange={(v) => handlePRFieldToggle('age', v)}
            color="var(--arc-accent-purple)"
          />
          <PRFieldToggle
            label="Target Branch"
            description="The base branch the PR merges into (→ main)"
            checked={prDisplay.target_branch}
            onChange={(v) => handlePRFieldToggle('target_branch', v)}
            color="var(--arc-accent-gold)"
          />
          <PRFieldToggle
            label="Draft Status"
            description="Shows 'Draft' label for draft PRs"
            checked={prDisplay.draft}
            onChange={(v) => handlePRFieldToggle('draft', v)}
            color="var(--arc-text-muted)"
          />
        </div>
      </section>

      <section {...searchGroup(PANE_BEHAVIOUR_TITLE)} className="space-y-4">
        <div className="space-y-1">
          <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">{PANE_BEHAVIOUR_TITLE}</h3>
          <p className="text-xs text-[var(--arc-text-muted)]">{getPaneBehaviourDescription(skin.ownPullRequestList)}</p>
        </div>

        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
          <Label className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
            <Clock className="w-4 h-4 text-[var(--arc-accent-cyan)]" />
            Auto-refresh interval
          </Label>
          <p className="text-xs text-[var(--arc-text-muted)]">How long to cache PR data before automatically refreshing in the background (minutes).</p>
          <div className="flex items-center gap-3">
            <Input
              type="number"
              min={5}
              max={1440}
              value={prCacheTTL}
              onChange={(e) => {
                const val = clampPRCacheTTLInput(e.target.value);
                setPrCacheTTL(val);
                void saveConfig({ pr_cache_ttl_minutes: val });
              }}
              className="w-24 bg-[var(--arc-bg-deep)] border-[var(--arc-border)] text-[var(--arc-text-primary)] h-8 text-sm"
            />
            <span className="text-xs text-[var(--arc-text-muted)]">minutes (default: 120)</span>
          </div>
        </Surface>

        {!skin.ownPullRequestList && (
          <PRFieldToggle
            label="Expanded view"
            description="Show the first lines of the PR description below the title"
            checked={prExpanded}
            onChange={(v) => {
              setPrExpanded(v);
              void saveConfig({ pr_expanded_view: v });
            }}
            color="var(--arc-accent-purple)"
          />
        )}
      </section>
    </SettingsPanel>
  );
}
