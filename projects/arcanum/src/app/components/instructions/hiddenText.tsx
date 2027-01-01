/**
 * Text that can come from a repository or an agent, with every character that
 * is not seen, or that reorders what is around it, written out as its code
 * point: what is on screen cannot differ from what is written.
 */
import { Fragment } from 'react';

// Format characters (the bidirectional and zero-width ones among them), the
// other ignorable ones, line and paragraph separators, and controls but tab.
const HIDDEN = /((?:(?!\t)[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}]))/u;

export const HIDDEN_TITLE = 'A character that is not normally visible';

/** `U+202E`, for one character. */
export const codePoint = (char: string) => `U+${char.codePointAt(0)!.toString(16).toUpperCase().padStart(4, '0')}`;

export function Visible({ text }: Readonly<{ text: string }>) {
  // The captured characters are the odd pieces.
  return text.split(HIDDEN).map((piece, index) =>
    index % 2 === 0 ? (
      // eslint-disable-next-line react/no-array-index-key -- pieces never move
      <Fragment key={index}>{piece}</Fragment>
    ) : (
      <span
        // eslint-disable-next-line react/no-array-index-key
        key={index}
        title={HIDDEN_TITLE}
        className="mx-px rounded border border-[var(--arc-accent-orange)] px-0.5 text-[10px] text-[var(--arc-text-primary)]"
      >
        {codePoint(piece)}
      </span>
    ),
  );
}
