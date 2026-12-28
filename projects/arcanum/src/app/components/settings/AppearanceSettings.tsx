import { Sparkles, Zap, Star, Hexagon, Wind, Orbit, Gem, SwatchBook, Type, PanelLeft, Tag } from 'lucide-react';
import { Switch } from '@loom/ui/switch';
import { AppearancePreview } from '../AppearancePreview';
import { TILE_PANEL_CLASS } from '../settingsPanelClasses';
import { searchGroup, searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import type { AnimationLayers } from '../BackgroundAnimation';
import { SettingsPanel, CollapsibleSection } from './SettingsSections';
import { FontSettings } from './FontSettings';
import { BackgroundGlyphsControl, LayerToggle } from './AnimationControls';
import { LayoutSettings } from './LayoutSettings';
import { SKIN_LABEL, RepoCardSettings } from './RepoCardSettings';
import { ThemePicker } from './ThemePicker';

function getDimmedClass(enabled: boolean): string {
  return enabled ? '' : 'opacity-40 pointer-events-none';
}

function areArrivalEffectsEnabled(layers: AnimationLayers): boolean {
  return layers.orbs && layers.glyphs && layers.connections;
}

function isEnergyOrbsDisabled(layers: AnimationLayers): boolean {
  return !layers.glyphs || !layers.connections;
}

/** The Appearance tab, under a live preview. */
export function AppearanceSettings({
  searching,
  animationEnabled,
  onAnimationToggle,
  animationLayers,
  onLayersChange,
}: Readonly<{
  searching: boolean;
  animationEnabled: boolean;
  onAnimationToggle: (enabled: boolean) => void;
  animationLayers: AnimationLayers;
  onLayersChange: (layers: AnimationLayers) => void;
}>) {
  const handleAnimationToggle = (checked: boolean) => {
    onAnimationToggle(checked);
  };

  const toggleLayer = (key: keyof AnimationLayers, value: boolean) => {
    onLayersChange({ ...animationLayers, [key]: value });
  };

  return (
    <SettingsPanel id="appearance" className="px-6 pt-0 pb-5 space-y-5">
      {/* Always-visible live preview, pinned to the top while scrolling */}
      <div {...searchable()} className={`${searching ? '' : 'sticky top-0 z-10'} -mx-6 px-6 pt-5 pb-3 bg-[var(--arc-bg-deep)] border-b border-[var(--arc-border)]`}>
        <AppearancePreview />
      </div>

      {/* Theme Selector */}
      <CollapsibleSection title="Theme" icon={<SwatchBook className="w-4 h-4 text-[var(--arc-accent-cyan)]" />} storageKey="arcanum-appearance-section-theme">
        <ThemePicker />
      </CollapsibleSection>

      {/* Font Configuration */}
      <CollapsibleSection title="Fonts" icon={<Type className="w-4 h-4 text-[var(--arc-accent-blue)]" />} storageKey="arcanum-appearance-section-fonts">
        <FontSettings />
      </CollapsibleSection>

      {/* Layout (sidebar icon size + workspace width) */}
      <CollapsibleSection title="Layout" icon={<PanelLeft className="w-4 h-4 text-[var(--arc-accent-gold)]" />} storageKey="arcanum-appearance-section-layout">
        <LayoutSettings />
      </CollapsibleSection>

      {/* Style (skin and repository cards) */}
      <CollapsibleSection title={SKIN_LABEL} icon={<Tag className="w-4 h-4 text-[var(--arc-accent-purple)]" />} storageKey="arcanum-appearance-section-repo-cards">
        <RepoCardSettings />
      </CollapsibleSection>

      {/* Background Animation */}
      <CollapsibleSection title="Background Animation" icon={<Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />} storageKey="arcanum-appearance-section-animation">
      {/* Master Animation Toggle */}
      <Surface as="div" {...searchable()} className={`flex items-center justify-between ${TILE_PANEL_CLASS}`}>
        <div className="space-y-1">
          <span className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
            <Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />
            Background Animation
          </span>
          <p className="text-xs text-[var(--arc-text-muted)]">Arcane Network — floating glyphs, constellation lines, and energy orbs</p>
        </div>
        <Switch
          checked={animationEnabled}
          onCheckedChange={handleAnimationToggle}
          className="data-[state=checked]:bg-[var(--arc-accent-purple)] data-[state=unchecked]:bg-[var(--arc-border)]"
        />
      </Surface>

      {/* Layer Toggles */}
      <div {...searchGroup('Layers')} className={`space-y-3 transition-opacity ${getDimmedClass(animationEnabled)}`}>
        <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider">Layers</p>

        <BackgroundGlyphsControl />

        <LayerToggle
          icon={<Hexagon className="w-3.5 h-3.5" />}
          label="Glyphs"
          description="Geometric shapes that drift and pulse"
          checked={animationLayers.glyphs}
          onChange={(v) => toggleLayer('glyphs', v)}
          color="var(--arc-accent-cyan)"
        />
        <LayerToggle
          icon={<Star className="w-3.5 h-3.5" />}
          label="Constellation Lines"
          description="Shimmering connections between nearby glyphs"
          checked={animationLayers.connections}
          onChange={(v) => toggleLayer('connections', v)}
          disabled={!animationLayers.glyphs}
          color="var(--arc-accent-blue)"
        />
        <LayerToggle
          icon={<Wind className="w-3.5 h-3.5" />}
          label="Dust Motes"
          description="Tiny particles with trails, attracted to glyphs"
          checked={animationLayers.dustMotes}
          onChange={(v) => toggleLayer('dustMotes', v)}
          color="var(--arc-accent-purple)"
        />
        <LayerToggle
          icon={<Gem className="w-3.5 h-3.5" />}
          label="Plugin Sigils"
          description="Persistent glyphs representing installed runes, aspects & cantrips"
          checked={animationLayers.pluginGlyphs}
          onChange={(v) => toggleLayer('pluginGlyphs', v)}
          color="var(--arc-accent-gold)"
        />
        <LayerToggle
          icon={<Orbit className="w-3.5 h-3.5" />}
          label="Energy Orbs"
          description="Glowing spheres traveling between glyphs"
          checked={animationLayers.orbs}
          onChange={(v) => toggleLayer('orbs', v)}
          disabled={isEnergyOrbsDisabled(animationLayers)}
          color="var(--arc-accent-cyan)"
        />

        {/* Arrival Effects (nested under orbs) */}
        <div {...searchGroup('Arrival Effects')} className={`ml-6 space-y-2 transition-opacity ${getDimmedClass(areArrivalEffectsEnabled(animationLayers))}`}>
          <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider">Arrival Effects</p>
          <LayerToggle
            icon={<Star className="w-3.5 h-3.5" />}
            label="Constellation Flare"
            description="Flash neighboring glyphs with an expanding ripple"
            checked={animationLayers.constellationFlare}
            onChange={(v) => toggleLayer('constellationFlare', v)}
            color="var(--arc-accent-cyan)"
            compact
          />
          <LayerToggle
            icon={<Sparkles className="w-3.5 h-3.5" />}
            label="Glyph Ignition"
            description="Target glyph fills solid and scales up"
            checked={animationLayers.glyphIgnition}
            onChange={(v) => toggleLayer('glyphIgnition', v)}
            color="var(--arc-accent-gold)"
            compact
          />
          <LayerToggle
            icon={<Zap className="w-3.5 h-3.5" />}
            label="Chain Lightning"
            description="Jagged arcs jump to nearby glyphs"
            checked={animationLayers.chainLightning}
            onChange={(v) => toggleLayer('chainLightning', v)}
            color="var(--arc-accent-blue)"
            compact
          />
          <LayerToggle
            icon={<Hexagon className="w-3.5 h-3.5" />}
            label="Phase Shift"
            description="Destination glyph morphs into a different shape"
            checked={animationLayers.phaseShift}
            onChange={(v) => toggleLayer('phaseShift', v)}
            color="var(--arc-accent-purple)"
            compact
          />
          <LayerToggle
            icon={<Wind className="w-3.5 h-3.5" />}
            label="Soul Split"
            description="Curved tendrils flow outward from impact"
            checked={animationLayers.soulSplit}
            onChange={(v) => toggleLayer('soulSplit', v)}
            color="var(--arc-accent-green)"
            compact
          />
        </div>
      </div>
      </CollapsibleSection>
    </SettingsPanel>
  );
}
