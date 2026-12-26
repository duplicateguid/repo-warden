/**
 * Search over the Settings tab. Settings are marked in the markup: a row with
 * {@link searchable}, a titled block of rows with {@link searchGroup}. A row's
 * searchable text is what it renders (label, description) plus the titles of
 * the groups around it, so no row carries a condition of its own.
 *
 * Filtering only marks elements hidden. Nothing is unmounted by it, so typed
 * input survives.
 */
import { useLayoutEffect, useState, type RefObject } from 'react';

const SETTING_ATTR = 'data-setting';
const GROUP_ATTR = 'data-setting-group';
const SKIP_ATTR = 'data-setting-skip';
export const HIDDEN_ATTR = 'data-setting-hidden';

/** Marks one setting row; `extra` is text to match that the row does not show. */
export function searchable(extra = ''): Record<string, string> {
  return { [SETTING_ATTR]: extra };
}

/** Marks a titled block of settings; its title matches every row inside. */
export function searchGroup(title: string): Record<string, string> {
  return { [GROUP_ATTR]: title };
}

/** Marks sample or preview content whose text must not be matched. */
export const SEARCH_SKIP: Readonly<Record<string, string>> = { [SKIP_ATTR]: '' };

export function normalizeQuery(query: string): string {
  return query.trim().toLowerCase();
}

function renderedText(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) return node.textContent ?? '';
  if (node instanceof Element && node.hasAttribute(SKIP_ATTR)) return '';
  return Array.from(node.childNodes, renderedText).join('');
}

function groupTitles(element: Element): string[] {
  const titles: string[] = [];
  let group = element.closest(`[${GROUP_ATTR}]`);
  while (group) {
    titles.push(group.getAttribute(GROUP_ATTR) ?? '');
    group = group.parentElement?.closest(`[${GROUP_ATTR}]`) ?? null;
  }
  return titles;
}

function rowMatches(row: Element, needle: string): boolean {
  const texts = [renderedText(row), row.getAttribute(SETTING_ATTR) ?? '', ...groupTitles(row)];
  return texts.some((text) => text.toLowerCase().includes(needle));
}

/**
 * Hides the rows under `root` that do not match `query`, and the groups left
 * with none. An empty query shows everything. Returns how many rows match.
 */
export function applySettingsSearch(root: Element, query: string): number {
  const needle = normalizeQuery(query);
  let matches = 0;
  for (const row of root.querySelectorAll(`[${SETTING_ATTR}]`)) {
    const match = needle === '' || rowMatches(row, needle);
    row.toggleAttribute(HIDDEN_ATTR, !match);
    if (match) matches += 1;
  }
  const visibleRow = `[${SETTING_ATTR}]:not([${HIDDEN_ATTR}])`;
  for (const group of root.querySelectorAll(`[${GROUP_ATTR}]`)) {
    group.toggleAttribute(HIDDEN_ATTR, needle !== '' && !group.querySelector(visibleRow));
  }
  return matches;
}

/**
 * Keeps the settings under `rootRef` filtered by `query`, including those that
 * render later. Returns how many rows match.
 */
export function useSettingsSearch(rootRef: RefObject<HTMLElement | null>, query: string): number {
  const [matches, setMatches] = useState(0);

  useLayoutEffect(() => {
    const root = rootRef.current;
    if (!root) return undefined;
    const apply = () => setMatches(applySettingsSearch(root, query));
    apply();
    if (normalizeQuery(query) === '') return undefined;
    const observer = new MutationObserver(apply);
    observer.observe(root, { childList: true, subtree: true, characterData: true });
    return () => observer.disconnect();
  }, [rootRef, query]);

  return matches;
}
