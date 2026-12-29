import { memo } from 'react';
import { SIGIL_CENTRE, SIGIL_RADIUS, sigilGeometry, sigilPointsAttr } from '../lib/sigil';

const FRAME_RADIUS = 46;

interface RepoSigilProps {
  name: string;
  /** Spin the outer ring, e.g. while the repo is syncing. */
  spinning?: boolean;
  className?: string;
}

/**
 * The sigil drawn on a Tarot-style repository card. Its shape comes from the
 * repo name alone (see `lib/sigil.ts`); its colour is inherited through
 * `currentColor`, so the caller sets it with a text colour class.
 */
function RepoSigilComponent({ name, spinning, className }: Readonly<RepoSigilProps>) {
  const g = sigilGeometry(name);
  return (
    <svg
      aria-hidden="true"
      data-testid="repo-sigil"
      viewBox="0 0 100 100"
      fill="none"
      stroke="currentColor"
      strokeWidth={2.2}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
    >
      <circle
        cx={SIGIL_CENTRE}
        cy={SIGIL_CENTRE}
        r={FRAME_RADIUS}
        strokeWidth={3.5}
        strokeDasharray={spinning ? '14 10' : undefined}
        className={spinning ? 'origin-center animate-spin motion-reduce:animate-none [animation-duration:3s]' : undefined}
      />
      <circle cx={SIGIL_CENTRE} cy={SIGIL_CENTRE} r={SIGIL_RADIUS} strokeDasharray="2 5" />
      <polygon points={sigilPointsAttr(g.vertices)} />
      {g.chords.map(([from, to]) => (
        <line key={`${from.x},${from.y}`} x1={from.x} y1={from.y} x2={to.x} y2={to.y} />
      ))}
      {g.innerVertices.length > 0 && <polygon points={sigilPointsAttr(g.innerVertices)} />}
      {g.coreRadius > 0 && <circle cx={SIGIL_CENTRE} cy={SIGIL_CENTRE} r={g.coreRadius} />}
      {g.vertices.map((p) => (
        <circle key={`${p.x},${p.y}`} cx={p.x} cy={p.y} r={3} fill="currentColor" stroke="none" />
      ))}
    </svg>
  );
}

export const RepoSigil = memo(RepoSigilComponent);

const RAY_COUNT = 36;
const RAY_BOX = 120;
const RAY_CENTRE = RAY_BOX / 2;
const RAY_INNER = 51;
const RAY_SHORT = 55;
const RAY_LONG = 59;

/** The ring of short strokes around a sigil, alternating long and short. */
export function sigilRays(): { x1: number; y1: number; x2: number; y2: number }[] {
  return Array.from({ length: RAY_COUNT }, (_, i) => {
    const a = (i / RAY_COUNT) * Math.PI * 2;
    const outer = i % 2 === 0 ? RAY_LONG : RAY_SHORT;
    return {
      x1: RAY_CENTRE + Math.cos(a) * RAY_INNER,
      y1: RAY_CENTRE + Math.sin(a) * RAY_INNER,
      x2: RAY_CENTRE + Math.cos(a) * outer,
      y2: RAY_CENTRE + Math.sin(a) * outer,
    };
  });
}

/**
 * Rays drawn behind a Tarot card's sigil. They sit still and faint until the
 * card is hovered, then turn slowly (see `.arc-sigil-rays` in skins/tarot-cards.css).
 */
function SigilRaysComponent({ className }: Readonly<{ className?: string }>) {
  return (
    <svg aria-hidden="true" data-testid="sigil-rays" viewBox={`0 0 ${RAY_BOX} ${RAY_BOX}`} fill="none" stroke="currentColor" strokeWidth={1} strokeLinecap="round" className={className}>
      {sigilRays().map((r) => (
        <line key={`${r.x1},${r.y1}`} x1={r.x1} y1={r.y1} x2={r.x2} y2={r.y2} />
      ))}
    </svg>
  );
}

export const SigilRays = memo(SigilRaysComponent);
