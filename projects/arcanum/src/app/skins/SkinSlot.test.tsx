import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import { AppearanceProvider } from '../context/AppearanceContext';
import { FIXTURE_REPO as REPO } from './fixtureRepo';
import { LAZY_LOAD_TEST_MS, LAZY_LOAD_WAIT } from './lazyLoadWait';
import { SKINS, type SkinDefinition, type SkinId } from './registry';
import { SkinSlot } from './SkinSlot';
import { useSkin } from './useSkin';

vi.mock('../api/client', () => ({
  api: {
    getConfig: vi.fn().mockResolvedValue({}),
    updateConfig: vi.fn().mockResolvedValue(undefined),
  },
}));

const STORAGE_KEY = 'arcanum-appearance';
const TEST_SKIN = 'bare' as SkinId;

function ActiveSkin() {
  return <span data-testid="skin">{useSkin().id}</span>;
}

function renderSlot(skin: string) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify({ skin }));
  return render(
    <DndProvider backend={HTML5Backend}>
      <AppearanceProvider>
        <ActiveSkin />
        <SkinSlot
          name="repoCard"
          fallback={<span>loading</span>}
          repo={REPO}
          index={0}
          onAction={() => {}}
          moveRepo={() => {}}
        />
      </AppearanceProvider>
    </DndProvider>,
  );
}

const cardStyleOf = (container: HTMLElement) =>
  container.querySelector(`[data-repo-card="${REPO.id}"]`)?.getAttribute('data-card-style') ?? null;

describe('SkinSlot', () => {
  afterEach(() => {
    localStorage.clear();
    delete (SKINS as Record<string, SkinDefinition>)[TEST_SKIN];
  });

  it.each([
    ['ledger', null],
    ['tarot', 'tarot'],
  ])('renders the %s presenter', async (skin, cardStyle) => {
    const { container } = renderSlot(skin);
    expect(await screen.findByText(REPO.name, undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
    await waitFor(() => expect(cardStyleOf(container)).toBe(cardStyle), LAZY_LOAD_WAIT);
  }, LAZY_LOAD_TEST_MS);

  it('falls back to Ledger for a skin with no slots', async () => {
    SKINS[TEST_SKIN] = { ...SKINS.tarot, id: TEST_SKIN, slots: {} };
    const { container } = renderSlot(TEST_SKIN);
    expect(screen.getByTestId('skin')).toHaveTextContent(TEST_SKIN);
    expect(await screen.findByText(REPO.name, undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
    expect(cardStyleOf(container)).toBeNull();
  }, LAZY_LOAD_TEST_MS);
});
