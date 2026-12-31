/** What both Instructions tables share. */
import { aboutTokens } from './instructionRows';

/** Gives a table set column shares (styles/surfaces.css). */
export const TABLE_CLASS = 'arc-instructions-table';
export const NUMERALS = 'tabular-nums lining-nums [font-family:var(--arc-ui-font)]';

/** A token estimate in a narrow column: `~1,450`, read out as "about 1,450". */
export function Tokens({ tokens }: Readonly<{ tokens: number }>) {
  const about = aboutTokens(tokens);
  return (
    <span className={NUMERALS} title={`${about} tokens`}>
      <span aria-hidden="true">~{tokens.toLocaleString('en-US')}</span>
      <span className="sr-only">{about}</span>
    </span>
  );
}
