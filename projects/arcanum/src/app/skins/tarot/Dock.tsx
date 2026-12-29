/**
 * The Tarot dock: a fan of mini paper cards, each with a Roman numeral and the
 * destination's icon, the active one raised with a gilt rim. It takes the same
 * props as the Ledger dock. Each link stays `--arc-dock-item` square, so the
 * header lays out the same; only the card drawn inside it is fanned.
 */
import { cn } from '@loom/utils';
import { Settings } from 'lucide-react';
import type { ComponentProps } from 'react';
import { NavLink } from 'react-router';
import type { Dock as LedgerDock } from '../../shell/Dock';
import { dockDestinations, type Destination } from '../../shell/destinations';
import { romanNumeral } from '../../lib/sigil';
import { CARD_FONT, paperClassName } from '../primitives/cardParts';

const SETTINGS_ID = 'settings';
const SETTINGS: Destination = { id: SETTINGS_ID, path: SETTINGS_ID, label: 'Settings', icon: Settings };

/** Degrees of tilt and pixels of drop for each step away from the middle card. */
const FAN_TILT = 3;
const FAN_DROP = 1;
const ACTIVE_LIFT = 'translateY(-4px)';

/** Where a card sits in the fan; the active card stands upright above it. */
function fanTransform(offset: number, active: boolean): string {
  if (active) return ACTIVE_LIFT;
  return `translateY(${Math.abs(offset) * FAN_DROP}px) rotate(${offset * FAN_TILT}deg)`;
}

interface FanCardProps {
  dest: Destination;
  numeral: string;
  /** Steps from the middle of the fan; negative to the left. */
  offset: number;
}

function FanCard({ dest, numeral, offset }: Readonly<FanCardProps>) {
  const Icon = dest.icon;
  return (
    <NavLink
      to={`/${dest.path}`}
      end={dest.end}
      title={dest.label}
      aria-label={dest.label}
      data-destination={dest.id}
      className="relative flex h-[var(--arc-dock-item)] w-[var(--arc-dock-item)] shrink-0 justify-center rounded-md aria-[current=page]:z-10"
    >
      {({ isActive }) => (
        // `data-pinned` is the card finish's gilt rim (skins/tarot-cards.css).
        <span
          data-dock-card
          data-pinned={isActive || undefined}
          style={{ transform: fanTransform(offset, isActive) }}
          className={cn(
            paperClassName(true),
            'flex h-full w-[82%] flex-col items-center justify-center rounded-md text-[var(--arc-text-primary)]',
          )}
        >
          <span aria-hidden="true" className={cn(CARD_FONT, 'text-[9px] leading-none')}>
            {numeral}
          </span>
          <Icon className="h-[var(--arc-dock-icon)] w-[var(--arc-dock-icon)] shrink-0" />
        </span>
      )}
    </NavLink>
  );
}

export function Dock({ destinationContext }: Readonly<ComponentProps<typeof LedgerDock>>) {
  const destinations = dockDestinations(destinationContext);
  const cards = [...destinations, SETTINGS];
  const middle = (cards.length - 1) / 2;
  const card = (dest: Destination, index: number) => (
    <FanCard key={dest.id} dest={dest} numeral={romanNumeral(index + 1)} offset={index - middle} />
  );

  return (
    <nav aria-label="Primary" className="flex shrink-0 items-center gap-1">
      {destinations.map(card)}
      <hr className="mx-1 my-0 h-6 w-px border-0 bg-[var(--arc-border)]" />
      {card(SETTINGS, destinations.length)}
    </nav>
  );
}
