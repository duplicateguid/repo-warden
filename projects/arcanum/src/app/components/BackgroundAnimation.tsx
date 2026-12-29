import { useEffect, useRef, useState } from 'react';
import type { InstalledPlugin, InstalledPluginType } from '../api/client';
import { startAnimation, type RunningAnimation } from './background/engine';
import type { AnimationSettings } from './background/scene';
import type { GlyphSet } from './background/shapes';
import { DEFAULT_ANIM_ACCENT, DEFAULT_ANIM_BASE, DEFAULT_LAYERS, type AnimationLayers, type RGB } from './background/types';

export { DEFAULT_LAYERS, type AnimationLayers, type RGB } from './background/types';
export type { GlyphSet } from './background/shapes';

const NO_PLUGINS: InstalledPlugin[] = [];

export function BackgroundAnimation({
  layers = DEFAULT_LAYERS,
  animBase = DEFAULT_ANIM_BASE,
  animAccent = DEFAULT_ANIM_ACCENT,
  lightMode = false,
  plugins = NO_PLUGINS,
  glyphSet = 'classic',
}: Readonly<{ layers?: AnimationLayers; animBase?: RGB[]; animAccent?: RGB[]; lightMode?: boolean; plugins?: InstalledPlugin[]; glyphSet?: GlyphSet }>) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const settingsRef = useRef<AnimationSettings>({ layers, animBase, animAccent, lightMode, glyphSet, plugins });
  const animationRef = useRef<RunningAnimation | null>(null);
  const [tooltip, setTooltip] = useState<{ x: number; y: number; name: string; type: InstalledPluginType; desc: string } | null>(null);

  // Keep the settings in sync without remounting the effect
  useEffect(() => {
    settingsRef.current = { layers, animBase, animAccent, lightMode, glyphSet, plugins };
  }, [layers, animBase, animAccent, lightMode, glyphSet, plugins]);

  useEffect(() => {
    const canvas = canvasRef.current;
    const ctx = canvas?.getContext('2d');
    if (!canvas || !ctx) return;
    const animation = startAnimation(canvas, ctx, settingsRef);
    animationRef.current = animation;
    return () => {
      animation.stop();
      animationRef.current = null;
    };
  }, []);

  // Tooltip hit-testing via document-level mousemove (non-intrusive)
  useEffect(() => {
    const HIT_RADIUS = 40;
    function onMouseMove(e: MouseEvent) {
      const pgs = animationRef.current?.pluginGlyphs() ?? [];
      if (!pgs.length) { setTooltip(null); return; }
      for (const pg of pgs) {
        if (pg.opacity < 0.05) continue;
        const dx = e.clientX - pg.x;
        const dy = e.clientY - pg.y;
        if (dx * dx + dy * dy < HIT_RADIUS * HIT_RADIUS) {
          setTooltip({ x: e.clientX, y: e.clientY, name: pg.pluginName, type: pg.pluginType, desc: pg.shortDescription });
          return;
        }
      }
      setTooltip(null);
    }

    document.addEventListener('mousemove', onMouseMove);
    return () => {
      document.removeEventListener('mousemove', onMouseMove);
    };
  }, []);

  const TYPE_LABELS: Record<InstalledPluginType, { label: string; color: string }> = {
    rune:    { label: 'Rune',    color: 'var(--arc-accent-gold)' },
    aspect:  { label: 'Aspect',  color: 'var(--arc-accent-purple)' },
  };

  return (
    <>
      <canvas
        ref={canvasRef}
        className="fixed inset-0 pointer-events-none"
        style={{ zIndex: -5 }}
      />
      {tooltip && (() => {
        const tooltipWidth = 236; // max-w-[220px] + px-3 padding
        const flipLeft = tooltip.x + tooltipWidth + 16 > globalThis.innerWidth;
        return (
          <div
            className="fixed pointer-events-none"
            style={{
              zIndex: 50,
              left: flipLeft ? tooltip.x - tooltipWidth - 8 : tooltip.x + 16,
              top: tooltip.y - 10,
              transition: 'opacity 0.15s ease',
            }}
          >
            <div className="bg-[var(--arc-bg-deep)]/95 border border-[var(--arc-border)]/60 rounded-lg px-3 py-2 shadow-xl backdrop-blur-sm max-w-[220px]">
              <div className="flex items-center gap-2 mb-0.5">
                <span className="font-semibold text-sm text-[var(--arc-text-primary)]">{tooltip.name}</span>
                <span
                  className="text-[10px] font-medium px-1.5 py-0.5 rounded-full"
                  style={{ color: TYPE_LABELS[tooltip.type].color, backgroundColor: `${TYPE_LABELS[tooltip.type].color}20` }}
                >
                  {TYPE_LABELS[tooltip.type].label}
                </span>
              </div>
              {tooltip.desc && (
                <p className="text-[11px] text-[var(--arc-text-muted)] leading-tight">{tooltip.desc}</p>
              )}
            </div>
          </div>
        );
      })()}
    </>
  );
}
