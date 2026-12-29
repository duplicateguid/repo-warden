import { memo } from 'react';

const FACE_WIDTH = 228;
const FACE_HEIGHT = 372;
const ICICLE_WIDTH = 212;
const ICICLE_HEIGHT = 14;
const CRACKS = [
  'M20 60L7 82M7 82l5 15M7 82L-15 90L-26 105L-26 134M-26 134l6 8M-26 134L-17 165L-1 190M-1 190l11 14M-1 190',
  'M200 150L191 159L191 185L205 217M205 217l13 12M205 217L232 248M232 248l-16 9M232 248L260 268L251 289M251 289l-7 14M251 289',
  'M60 330L67 362L93 392L104 404L132 436L146 449L152 464M152 464l16 20M152 464',
];
const ICICLES = 'M0.0 0L6.5 0L3.2 11.4ZM8.9 0L16.7 0L12.8 11.4ZM20.2 0L24.3 0L22.3 8.7ZM26.3 0L32.9 0L29.6 13.0ZM32.7 0L38.5 0L35.6 6.5ZM39.9 0L46.2 0L43.0 4.1ZM46.3 0L51.5 0L48.9 13.2ZM53.3 0L57.9 0L55.6 12.0ZM57.9 0L64.3 0L61.1 5.3ZM63.7 0L71.2 0L67.4 6.1ZM71.4 0L79.3 0L75.4 12.7ZM79.9 0L87.8 0L83.8 9.4ZM90.2 0L95.0 0L92.6 13.4ZM96.5 0L104.4 0L100.4 12.9ZM105.0 0L110.4 0L107.7 5.7ZM110.4 0L114.6 0L112.5 7.0ZM115.7 0L119.7 0L117.7 10.8ZM120.2 0L125.4 0L122.8 12.2ZM126.4 0L131.7 0L129.0 8.8ZM133.4 0L137.6 0L135.5 13.8ZM137.2 0L144.2 0L140.7 12.4ZM143.6 0L150.7 0L147.2 7.7ZM152.5 0L156.5 0L154.5 4.5ZM156.6 0L164.4 0L160.5 6.0ZM167.2 0L174.9 0L171.0 13.4ZM175.7 0L181.1 0L178.4 9.2ZM183.1 0L187.5 0L185.3 11.5ZM189.2 0L196.7 0L192.9 4.4ZM200.1 0L204.5 0L202.3 7.4ZM205.7 0L213.3 0L209.5 7.4Z';
const STRETCH = 'none';

/**
 * The ice over a frozen Tarot card: a sheet with frosted corners (drawn by
 * `.arc-ice-sheet` in skins/tarot-cards.css), cracks, and short, translucent icicles under the top edge that leave the numerals readable. It
 * lets the pointer through, so the card beneath stays clickable.
 */
function FrostOverlayComponent() {
  return (
    <div aria-hidden="true" data-testid="frost-overlay" className="pointer-events-none absolute inset-0 z-20 overflow-hidden rounded-[inherit]">
      <div className="arc-ice-sheet absolute inset-0" />
      <svg viewBox={`0 0 ${FACE_WIDTH} ${FACE_HEIGHT}`} preserveAspectRatio={STRETCH} fill="none" strokeWidth={1} className="arc-ice-cracks absolute inset-0 h-full w-full">
        {CRACKS.map((d) => <path key={d} d={d} vectorEffect="non-scaling-stroke" />)}
      </svg>
      <svg viewBox={`0 0 ${ICICLE_WIDTH} ${ICICLE_HEIGHT}`} preserveAspectRatio={STRETCH} className="arc-icicles absolute inset-x-1.5 top-1 h-[14px] opacity-60 w-[calc(100%-0.75rem)]">
        <defs>
          <linearGradient id="arc-icicle-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" stopColor="#ffffff" />
            <stop offset="1" stopColor="#9fd0f5" stopOpacity={0.75} />
          </linearGradient>
        </defs>
        <path d={ICICLES} fill="url(#arc-icicle-fill)" />
      </svg>
    </div>
  );
}

export const FrostOverlay = memo(FrostOverlayComponent);
