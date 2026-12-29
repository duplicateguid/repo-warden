/**
 * Shared control vocabulary for the dashboard's toolbars.
 *
 * Before this existed, the Repositories toolbar drew its buttons at
 * `px-5 py-2.5` with `border-2` and 20px icons, while every other control in the
 * app used a 1px border and 14–16px icons — three button sizes and five icon
 * sizes across one screen. Consistency is the whole point of a product surface:
 * the same conceptual weight should get the same visual weight everywhere, so
 * toolbars compose from these strings instead of inventing geometry per view.
 *
 * Roles:
 *   primary   — the one action the screen exists to offer. Solid accent fill.
 *   secondary — supporting actions. Neutral surface, 1px border.
 *   toggle    — reveals or changes a view mode. Neutral when off, *tinted*
 *               (not solid) when on, so it can never out-shout the primary.
 */

/** Geometry + motion shared by every toolbar control. One height, one radius. */
export const TOOLBAR_BUTTON_BASE =
  'inline-flex items-center gap-2 h-9 px-3.5 rounded-md border text-sm whitespace-nowrap ' +
  'transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] ' +
  'disabled:opacity-50 disabled:cursor-not-allowed';

/** Icon size for toolbar controls. */
export const TOOLBAR_ICON = 'w-4 h-4 shrink-0';

export const TOOLBAR_PRIMARY =
  `${TOOLBAR_BUTTON_BASE} bg-[var(--arc-accent-cyan)] border-[var(--arc-accent-cyan)] ` +
  'text-[var(--arc-bg-deep)] font-medium hover:bg-[var(--arc-accent-bright)] hover:border-[var(--arc-accent-bright)]';

export const TOOLBAR_SECONDARY =
  `${TOOLBAR_BUTTON_BASE} bg-[var(--arc-bg-hover)] border-[var(--arc-border)] ` +
  'text-[var(--arc-text-primary)] hover:bg-[var(--arc-border)]';


/**
 * Square, icon-only variant of the toolbar controls. Same height and radius as
 * the labelled buttons so mixed toolbars still line up on one baseline. Callers
 * must supply an `aria-label`, since there is no visible text.
 */
export function toolbarIconButton(on = false): string {
  return `${toolbarToggle(on)} w-9 px-0 justify-center`;
}

/*
 * ── Accent-tinted actions and badges ──────────────────────────────────────
 *
 * Shared action language: a control or badge that carries an accent hue.
 * Before this existed, ~37 sites hand-wrote the same class string, and every one
 * of them made the same mistake — painting the *label* in the accent while
 * tinting the *background* with that same accent:
 *
 *   bg-[var(--arc-accent-purple)]/20 text-[var(--arc-accent-purple)]
 *   hover:bg-[var(--arc-accent-purple)]/30
 *
 * That pairing cannot be rescued by lifting the accent token, which is the thing
 * most likely to be tried first. The tint is *derived from* the accent, so
 * raising the accent raises the ink and the background together and the ratio
 * barely moves. Measured over the four surfaces one of these controls can land
 * on, accent ink on its own alpha tint sat below the 4.5:1 small-text floor in
 * 59 of 128 theme/accent/surface combinations at `/15` and 108 of 128 at `/30`,
 * worst case 2.36:1 — and hover was always the worst state, which is exactly
 * backwards, because that is the moment the user commits. Those figures are from
 * *after* the accents were lifted to the text floor; before that they were 64 and
 * 108. That is the whole argument in one line: the fix has to be structural.
 *
 * Two rules, both asserted in `controls.contrast.test.ts`:
 *
 * 1. **The fill is an opaque `color-mix`, not an alpha tint.** A `/20` tint is
 *    transparent, so the control's real background is whatever happens to be
 *    behind it — these buttons land on `--arc-bg-deep` inside a dialog and on
 *    `--arc-bg-surface` inside a panel, and the alpha measurements above swing by
 *    more than a full ratio point across those backdrops. That makes the contrast
 *    unknowable, and unknowable contrast cannot be asserted. Mixing against
 *    `--arc-bg-surface` makes the fill deterministic per theme.
 *    `testing/contrast.ts#mixOklab` mirrors this exact `color-mix`, so the guard
 *    computes the colour the browser actually paints.
 *
 * 2. **The label is ink from the text ramp, never an accent.** Accents are tuned
 *    to the 3:1 *non-text* floor (see the accent matrix in
 *    `themes.contrast.test.ts`) because they were designed as dots, borders and
 *    glyphs. The moment one spells a word it owes 4.5:1. Hue survives in the fill
 *    and the border, which are non-text and legitimately sit at 3:1.
 *
 * The percentages are not free parameters. Hover is the tight one: at 24% the
 * full-strength border still clears 3:1 against the fill it encloses (3.08:1,
 * the since-removed dracula/purple; 28% drops it to 2.88:1) and the label still clears 4.5:1
 * (5.04:1, the since-removed catppuccin-mocha/green; 32% drops it to 4.20:1). The resting 10% is
 * pinned from the other side — it has to sit far enough below the hover fill to
 * read as a different state, and it moves 0.050 in OKLab lightness, above the
 * 0.04 step the text ramp already uses as "visibly separate".
 *
 * The border clears 3:1 against its own fill in *both* states. That is a recent
 * luxury: before the accent tokens were lifted to the text floor the hover
 * fill closed to 2.58:1 and the inner edge was allowed to fade on the argument
 * that convergence *is* the hover signal. It no longer has to, so the guard now
 * asserts the stronger property in both states rather than preserving the excuse.
 */

/** The accents this vocabulary paints. Others exist, but nothing composes them. */
export type AccentName = 'purple' | 'cyan' | 'green' | 'red' | 'blue' | 'orange';

/**
 * Accent CSS custom-property names, kept as *names* rather than pre-built class
 * strings: the class strings below must stay literal for Tailwind's source
 * scanner to emit them, so this is what the contrast guard resolves against the
 * palette when it checks that a skin names the accent it claims to.
 */
export const ACCENT_TOKEN: Record<AccentName, string> = {
  purple: '--arc-accent-purple',
  cyan: '--arc-accent-cyan',
  green: '--arc-accent-green',
  red: '--arc-accent-red',
  blue: '--arc-accent-blue',
  orange: '--arc-accent-orange',
};

/** How much accent is mixed into `--arc-bg-surface` for a resting fill. */
export const ACCENT_FILL_PERCENT = 10;

/** How much accent is mixed in on hover. Must exceed the resting mix. */
export const ACCENT_FILL_HOVER_PERCENT = 24;

/** Sizes for accent actions. Three, replacing the five that grew by hand. */
export type ActionSize = 'sm' | 'md' | 'lg';

/** Geometry and motion shared by every accent action. */
export const ACTION_BASE =
  'inline-flex items-center justify-center whitespace-nowrap rounded-md border font-medium ' +
  'transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] ' +
  'disabled:opacity-50 disabled:cursor-not-allowed';

export const ACTION_SIZE: Record<ActionSize, string> = {
  sm: 'gap-1.5 px-2.5 py-1 text-[11px]',
  md: 'gap-1.5 px-3 py-1.5 text-xs',
  lg: 'gap-2 px-4 py-2 text-sm',
};

/**
 * The one ink an accent-tinted control may use. Exported so sites that cannot
 * take the whole action still take the ink from here rather than re-deciding it.
 */
export const ACTION_INK = 'text-[var(--arc-text-primary)]';

/**
 * The resting fill on its own, for sites whose geometry cannot accept a whole
 * action (a segmented pill toolbar, a tinted parent that is only a *backdrop*
 * for a label elsewhere in its subtree).
 *
 * Written out per accent rather than built from `ACCENT_TOKEN` because Tailwind
 * scans source text: a class name assembled at runtime is invisible to it and
 * would ship as an unstyled button. Concatenating whole literals, as the skins
 * below do, is safe — the literal each scanner sees is still complete.
 */
export const ACCENT_FILL: Record<AccentName, string> = {
  purple: 'bg-[color-mix(in_oklab,var(--arc-accent-purple)_10%,var(--arc-bg-surface))]',
  cyan: 'bg-[color-mix(in_oklab,var(--arc-accent-cyan)_10%,var(--arc-bg-surface))]',
  green: 'bg-[color-mix(in_oklab,var(--arc-accent-green)_10%,var(--arc-bg-surface))]',
  red: 'bg-[color-mix(in_oklab,var(--arc-accent-red)_10%,var(--arc-bg-surface))]',
  blue: 'bg-[color-mix(in_oklab,var(--arc-accent-blue)_10%,var(--arc-bg-surface))]',
  orange: 'bg-[color-mix(in_oklab,var(--arc-accent-orange)_10%,var(--arc-bg-surface))]',
};

/** The hover fill on its own. Same reason for existing as `ACCENT_FILL`. */
export const ACCENT_HOVER_FILL: Record<AccentName, string> = {
  purple: 'hover:bg-[color-mix(in_oklab,var(--arc-accent-purple)_24%,var(--arc-bg-surface))]',
  cyan: 'hover:bg-[color-mix(in_oklab,var(--arc-accent-cyan)_24%,var(--arc-bg-surface))]',
  green: 'hover:bg-[color-mix(in_oklab,var(--arc-accent-green)_24%,var(--arc-bg-surface))]',
  red: 'hover:bg-[color-mix(in_oklab,var(--arc-accent-red)_24%,var(--arc-bg-surface))]',
  blue: 'hover:bg-[color-mix(in_oklab,var(--arc-accent-blue)_24%,var(--arc-bg-surface))]',
  orange: 'hover:bg-[color-mix(in_oklab,var(--arc-accent-orange)_24%,var(--arc-bg-surface))]',
};

/** Full-strength accent border. Non-text, so the 3:1 floor is the right one. */
export const ACCENT_BORDER: Record<AccentName, string> = {
  purple: 'border-[var(--arc-accent-purple)]',
  cyan: 'border-[var(--arc-accent-cyan)]',
  green: 'border-[var(--arc-accent-green)]',
  red: 'border-[var(--arc-accent-red)]',
  blue: 'border-[var(--arc-accent-blue)]',
  orange: 'border-[var(--arc-accent-orange)]',
};

/** Fill, hover fill, border and ink for an accent action. */
export const ACTION_SKIN: Record<AccentName, string> = {
  purple: `${ACCENT_BORDER.purple} ${ACTION_INK} ${ACCENT_FILL.purple} ${ACCENT_HOVER_FILL.purple}`,
  cyan: `${ACCENT_BORDER.cyan} ${ACTION_INK} ${ACCENT_FILL.cyan} ${ACCENT_HOVER_FILL.cyan}`,
  green: `${ACCENT_BORDER.green} ${ACTION_INK} ${ACCENT_FILL.green} ${ACCENT_HOVER_FILL.green}`,
  red: `${ACCENT_BORDER.red} ${ACTION_INK} ${ACCENT_FILL.red} ${ACCENT_HOVER_FILL.red}`,
  blue: `${ACCENT_BORDER.blue} ${ACTION_INK} ${ACCENT_FILL.blue} ${ACCENT_HOVER_FILL.blue}`,
  orange: `${ACCENT_BORDER.orange} ${ACTION_INK} ${ACCENT_FILL.orange} ${ACCENT_HOVER_FILL.orange}`,
};

/**
 * Fill and ink for a *static* accent badge — a count bubble, a `FEATURE` tag, a
 * cited-quote chip. Colour only: badges are genuinely different shapes, so each
 * site keeps its own radius and padding. What they must not keep is their own
 * opinion about which colour the label is.
 *
 * No hover variant, because a badge is not a control. Sites that tint a *parent*
 * and rely on it as the backdrop for a label compose this on the parent, so the
 * label's real background stays deterministic.
 */
export const BADGE_SKIN: Record<AccentName, string> = {
  purple: `${ACCENT_FILL.purple} ${ACTION_INK}`,
  cyan: `${ACCENT_FILL.cyan} ${ACTION_INK}`,
  green: `${ACCENT_FILL.green} ${ACTION_INK}`,
  red: `${ACCENT_FILL.red} ${ACTION_INK}`,
  blue: `${ACCENT_FILL.blue} ${ACTION_INK}`,
  orange: `${ACCENT_FILL.orange} ${ACTION_INK}`,
};

/** Toggle control, `on` reflecting whether the mode it controls is active. */
export function toolbarToggle(on: boolean): string {
  return on
    ? `${TOOLBAR_BUTTON_BASE} ${ACCENT_FILL.cyan} ${ACCENT_BORDER.cyan} ${ACTION_INK}`
    : `${TOOLBAR_BUTTON_BASE} bg-[var(--arc-bg-alt)] border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-surface)] hover:text-[var(--arc-text-primary)]`;
}

/** An accent-tinted action: one geometry, one colour treatment, every size. */
export function accentAction(accent: AccentName, size: ActionSize = 'md'): string {
  return `${ACTION_BASE} ${ACTION_SIZE[size]} ${ACTION_SKIN[accent]}`;
}

/** A static accent-tinted badge. Geometry stays with the call site. */
export function accentBadge(accent: AccentName): string {
  return BADGE_SKIN[accent];
}

const SECTION_ICON_BASE =
  'relative inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md border ' +
  'transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)]';

/**
 * A small square icon toggle that sits on a section divider line. Callers must
 * supply an `aria-label`, since there is no visible text.
 */
export function sectionIconButton(on = false): string {
  return on
    ? `${SECTION_ICON_BASE} ${ACCENT_FILL.cyan} ${ACCENT_BORDER.cyan} ${ACTION_INK}`
    : `${SECTION_ICON_BASE} bg-[var(--arc-bg-alt)] border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-surface)] hover:text-[var(--arc-text-primary)]`;
}
