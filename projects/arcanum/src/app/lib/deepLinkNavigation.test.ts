// @vitest-environment node
import { describe, it, expect, vi, afterEach } from 'vitest';
import {
  notificationDeepLink,
  requestDeepLink,
  subscribeDeepLink,
} from './deepLinkNavigation';

const unsubscribes: (() => void)[] = [];

function listen(fn: (url: string) => void) {
  const off = subscribeDeepLink(fn);
  unsubscribes.push(off);
  return off;
}

afterEach(() => {
  while (unsubscribes.length > 0) unsubscribes.pop()!();
});

describe('notificationDeepLink', () => {
  const cases: { name: string; url: string | undefined; want: string | undefined }[] = [
    {
      name: 'an app-relative path is followable',
      url: '/settings?section=updates&source=test',
      want: '/settings?section=updates&source=test',
    },
    { name: 'a bare route is followable', url: '/settings', want: '/settings' },
    { name: 'padding is trimmed', url: '  /settings  ', want: '/settings' },
    { name: 'no url is no destination', url: undefined, want: undefined },
    { name: 'an empty url is no destination', url: '', want: undefined },
    { name: 'blank is no destination', url: '   ', want: undefined },
    {
      // Handed to the router this resolves as a relative path and lands nowhere.
      name: 'an absolute url is not a destination',
      url: 'https://example.com/settings',
      want: undefined,
    },
    {
      // Passes a naive "starts with /" test while naming another origin
      // entirely, which is the whole reason the rule lives in one place.
      name: 'a protocol-relative url is refused',
      url: '//evil.example.com/settings',
      want: undefined,
    },
    {
      // The WHATWG parser treats a backslash as a separator for special
      // schemes, so this resolves exactly like `//evil.example.com`.
      name: 'a backslash-separated authority is refused',
      url: '/\\evil.example.com/settings',
      want: undefined,
    },
    {
      // The parser strips embedded tabs and newlines before resolving, so this
      // is another spelling of the protocol-relative form.
      name: 'a tab smuggling a separator is refused',
      url: '/\t/evil.example.com',
      want: undefined,
    },
    {
      name: 'a newline smuggling a separator is refused',
      url: '/\n/evil.example.com',
      want: undefined,
    },
    {
      name: 'an unescaped space in a path is refused',
      url: '/settings /x',
      want: undefined,
    },
    { name: 'a relative path with no leading slash is refused', url: 'settings', want: undefined },
    { name: 'a bare slash is a path', url: '/', want: '/' },
  ];

  for (const { name, url, want } of cases) {
    it(name, () => {
      expect(notificationDeepLink(url)).toBe(want);
    });
  }
});

describe('requestDeepLink', () => {
  it('delivers the url to a subscriber', () => {
    const seen = vi.fn();
    listen(seen);
    expect(requestDeepLink('/settings?section=updates&source=test')).toBe(true);
    expect(seen).toHaveBeenCalledWith('/settings?section=updates&source=test');
  });

  it('delivers the trimmed url rather than the raw one', () => {
    const seen = vi.fn();
    listen(seen);
    requestDeepLink('  /settings  ');
    expect(seen).toHaveBeenCalledWith('/settings');
  });

  it('reaches every subscriber', () => {
    const first = vi.fn();
    const second = vi.fn();
    listen(first);
    listen(second);
    requestDeepLink('/settings');
    expect(first).toHaveBeenCalledOnce();
    expect(second).toHaveBeenCalledOnce();
  });

  // The first-paint case: a notification can arrive before the routed tree has
  // mounted, and the caller is told so rather than believing it navigated.
  it('reports that nobody was listening', () => {
    expect(requestDeepLink('/settings')).toBe(false);
  });

  it('refuses a url that is not followable, even with a listener', () => {
    const seen = vi.fn();
    listen(seen);
    expect(requestDeepLink('//evil.example.com')).toBe(false);
    expect(seen).not.toHaveBeenCalled();
  });

  it('stops delivering after unsubscribe', () => {
    const seen = vi.fn();
    const off = subscribeDeepLink(seen);
    off();
    expect(requestDeepLink('/settings')).toBe(false);
    expect(seen).not.toHaveBeenCalled();
  });

  // A listener that unsubscribes itself while being notified must not corrupt
  // the walk over the rest of them, which is why delivery iterates a copy.
  it('tolerates a listener that unsubscribes during delivery', () => {
    const second = vi.fn();
    const off = subscribeDeepLink(() => off());
    listen(second);
    expect(() => requestDeepLink('/settings')).not.toThrow();
    expect(second).toHaveBeenCalledOnce();
  });
});

/**
 * The guard exists because an unroutable path is not inert: react-router hands
 * it to `history.pushState`, which throws for a cross-origin result, and the
 * catch falls through to `location.assign`. So "refused" is asserted against
 * what the URL parser would actually resolve, not against the string's shape.
 */
describe('notificationDeepLink refuses anything that resolves off-origin', () => {
  const origin = 'https://arcanum.local/settings';
  const hostile = [
    '//evil.example.com/x',
    '/\\evil.example.com/x',
    '/\t/evil.example.com',
    '/\n/evil.example.com',
    '/\r/evil.example.com',
  ];

  for (const url of hostile) {
    it(`refuses ${JSON.stringify(url)}, which resolves to another origin`, () => {
      // The premise: this really does escape the origin when resolved.
      expect(new URL(url, origin).origin).not.toBe('https://arcanum.local');
      expect(notificationDeepLink(url)).toBeUndefined();
    });
  }

  it('still admits an ordinary deep link', () => {
    const link = '/settings?section=updates&source=test';
    expect(new URL(link, origin).origin).toBe('https://arcanum.local');
    expect(notificationDeepLink(link)).toBe(link);
  });
});
