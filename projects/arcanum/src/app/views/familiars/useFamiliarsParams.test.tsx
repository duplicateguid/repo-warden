import { act, renderHook } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router';
import { describe, expect, it } from 'vitest';
import { useFamiliarsParams } from './useFamiliarsParams';

const BEFORE = '/before';
const TAB = '/familiars?tab=instructions';

/** The hook on `url`, with a page before it in the history. */
function setup(url = TAB) {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <MemoryRouter initialEntries={[BEFORE, url]} initialIndex={1}>
      {children}
    </MemoryRouter>
  );
  const { result } = renderHook(
    () => {
      const { pathname, search } = useLocation();
      return { params: useFamiliarsParams(), navigate: useNavigate(), url: `${pathname}${search}` };
    },
    { wrapper },
  );
  return {
    url: () => result.current.url,
    params: () => result.current.params,
    go: (by: number) => act(() => void result.current.navigate(by)),
  };
}

describe('useFamiliarsParams', () => {
  it('writes a filter in place, so that Back leaves the page', () => {
    const page = setup();
    act(() => page.params().set({ sel: 'kite' }));
    expect(page.url()).toBe(`${TAB}&sel=kite`);
    page.go(-1);
    expect(page.url()).toBe(BEFORE);
  });

  it('closes a dialog on Back, and opens it again on Forward', () => {
    const page = setup();
    act(() => page.params().openDialog({ file: 'main' }));
    expect(page.params().file).toBe('main');
    page.go(-1);
    expect(page.url()).toBe(TAB);
    page.go(1);
    expect(page.url()).toBe(`${TAB}&file=main`);
  });

  it('leaves no entry behind when a dialog is closed, also when that is asked twice', () => {
    const page = setup();
    act(() => page.params().openDialog({ file: 'main' }));
    act(() => {
      page.params().closeDialog();
      page.params().closeDialog();
    });
    expect(page.url()).toBe(TAB);
    page.go(-1);
    expect(page.url()).toBe(BEFORE);
  });

  it('closes a second dialog as it did the first', () => {
    const page = setup();
    for (const file of ['a', 'b']) {
      act(() => page.params().openDialog({ file }));
      expect(page.params().file).toBe(file);
      act(() => page.params().closeDialog());
      expect(page.url()).toBe(TAB);
    }
  });

  it('opens a dialog in place of an open one', () => {
    const page = setup();
    act(() => page.params().openDialog({ file: 'main' }));
    act(() => page.params().openDialog({ proposal: 'p1' }));
    expect(page.url()).toBe(`${TAB}&proposal=p1`);
    page.go(-1);
    expect(page.url()).toBe(TAB);
  });

  it('keeps what it selects for the page under the dialog', () => {
    const page = setup(`${TAB}&kind=drift`);
    act(() => page.params().openDialog({ proposal: 'p1' }, { sel: 'kite', kind: null }));
    expect(page.url()).toBe(`${TAB}&sel=kite&proposal=p1`);
    page.go(-1);
    expect(page.url()).toBe(`${TAB}&sel=kite`);
  });

  it('stays in the dialog entry when a filter changes under it', () => {
    const page = setup();
    act(() => page.params().openDialog({ file: 'main' }));
    act(() => page.params().set({ sel: 'kite' }));
    act(() => page.params().closeDialog());
    expect(page.url()).toBe(TAB);
  });

  it('closes a dialog that a link opened without leaving the page', () => {
    const page = setup(`${TAB}&file=main`);
    act(() => page.params().closeDialog());
    expect(page.url()).toBe(TAB);
    page.go(-1);
    expect(page.url()).toBe(BEFORE);
  });
});
