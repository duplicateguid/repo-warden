import { useEffect } from 'react';
import { useLocation, useNavigate } from 'react-router';

/** Tags whose focused Escape should clear/blur the field rather than navigate. */
const EDITABLE_TAGS = new Set(['INPUT', 'TEXTAREA', 'SELECT']);

/** True when the event originated from a text field or contenteditable element. */
function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return EDITABLE_TAGS.has(target.tagName) || target.isContentEditable;
}

/**
 * True when a Radix overlay (dialog, alert dialog, popover, menu, listbox) is
 * open. Such overlays handle Escape themselves (close-on-escape), so the global
 * shortcut must defer to them rather than yank the user to the home screen.
 */
function hasOpenOverlay(): boolean {
  return document.querySelector(
    '[data-state="open"][role="dialog"], ' +
      '[data-state="open"][role="alertdialog"], ' +
      '[data-state="open"][role="menu"], ' +
      '[data-state="open"][role="listbox"], ' +
      '[role="dialog"][data-state="open"]',
  ) !== null;
}

/**
 * Global keyboard shortcut: pressing Escape returns to the home screen (`/`),
 * mirroring a click on the Arcanum logo, from any destination (Settings, a repo
 * detail page, Clusters, Pull Requests, …).
 *
 * It intentionally yields to higher-priority Escape handlers so it never feels
 * like it's stealing the key: it does nothing when an overlay is open, when the
 * event was already handled (`defaultPrevented`), when focus is in a text field
 * (let Escape blur/clear first), or when already at the home route.
 */
export function useEscapeToHome(): void {
  const navigate = useNavigate();
  const location = useLocation();

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.key !== 'Escape' || event.defaultPrevented) return;
      if (isEditableTarget(event.target)) return;
      if (hasOpenOverlay()) return;
      if (location.pathname === '/') return;
      navigate('/');
    }

    globalThis.addEventListener('keydown', onKeyDown);
    return () => globalThis.removeEventListener('keydown', onKeyDown);
  }, [navigate, location.pathname]);
}
