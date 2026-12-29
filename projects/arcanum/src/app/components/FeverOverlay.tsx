import { memo } from 'react';

export type SickLevel = 'high' | 'critical';

type Spot = readonly [left: number, top: number, size: number];

// Fixed positions, in percent of the card face, so every card sweats the same way and nothing shifts between renders.
const BEADS: readonly Spot[] = [
  [34, 19, 3],
  [12, 53, 5],
  [57, 87, 4],
  [9, 44, 3],
  [27, 55, 3],
  [79, 16, 4],
  [61, 57, 3],
  [57, 41, 4],
  [10, 82, 5],
  [43, 54, 5],
  [55, 66, 3],
  [57, 63, 5],
  [15, 69, 3],
  [60, 50, 6],
  [74, 47, 6],
  [38, 27, 4],
  [68, 27, 5],
  [52, 84, 6],
  [31, 93, 3],
  [51, 20, 5],
];
const SCORCHES: readonly Spot[] = [
  [49, 0, 30],
  [15, 0, 41],
  [0, 32, 23],
  [100, 80, 45],
  [100, 91, 39],
  [19, 0, 40],
  [0, 66, 42],
  [84, 0, 33],
  [36, 0, 35],
  [0, 45, 25],
];
const HIGH_BEADS = 12;
const BEAD_STRETCH = 1.4;

function spotStyle([left, top, size]: Spot, stretch = 1) {
  return { left: `${left}%`, top: `${top}%`, width: size, height: size * stretch };
}

/**
 * The fever over a Tarot card whose repository has high or critical
 * vulnerabilities: a hot flush from the edges and beads of sweat, and for
 * critical more sweat and scorch marks along the edges. The colours come from
 * `.arc-paper-card[data-sick]` in skins/tarot-cards.css. It lets the pointer through, so the
 * card beneath stays clickable.
 */
function FeverOverlayComponent({ level }: Readonly<{ level: SickLevel }>) {
  const critical = level === 'critical';
  const beads = critical ? BEADS : BEADS.slice(0, HIGH_BEADS);
  return (
    <div aria-hidden="true" data-testid="fever-overlay" className="pointer-events-none absolute inset-0 z-20 overflow-hidden rounded-[inherit]">
      <div className="arc-fever-flush absolute inset-0" />
      {critical && SCORCHES.map((spot) => <span key={spot.join()} data-testid="fever-scorch" className="arc-fever-scorch" style={spotStyle(spot)} />)}
      {beads.map((spot) => <span key={spot.join()} data-testid="fever-bead" className="arc-fever-bead" style={spotStyle(spot, BEAD_STRETCH)} />)}
    </div>
  );
}

export const FeverOverlay = memo(FeverOverlayComponent);
