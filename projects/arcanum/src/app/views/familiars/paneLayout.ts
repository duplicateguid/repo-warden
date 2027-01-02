/**
 * How a table and the details pane share the page: side by side, and in a window
 * under 900px wide the pane below the table. There it stays in view at the foot
 * while the table scrolls, so that what a click selects can be seen.
 *
 * They go in a size container that scrolls, so that the pane is never taller than
 * the room it sticks in.
 */
export const TABLE_AND_PANE = 'flex items-start gap-3 max-[900px]:flex-col max-[900px]:items-stretch';

/** The margin keeps a row that the keyboard moves to clear of the pane over the foot. */
export const TABLE_COLUMN = 'min-w-0 flex-1 max-[900px]:flex-none max-[900px]:[&_[tabindex]]:scroll-mb-[48cqh]';

/** The pane without its width, which is for the window where it is beside the table. */
export const PANE =
  'sticky top-0 max-h-[100cqh] shrink-0 overflow-y-auto max-[900px]:top-auto max-[900px]:-bottom-3 max-[900px]:max-h-[45cqh] max-[900px]:w-full';
