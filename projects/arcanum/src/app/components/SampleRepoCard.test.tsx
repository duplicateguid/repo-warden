import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from '@testing-library/react';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import { SampleRepoCard } from './SampleRepoCard';
import { AppearanceProvider } from '../context/AppearanceContext';
import { DEFAULT_APPEARANCE } from '../lib/fonts';
import type { SkinId } from '../skins/registry';

vi.mock('../api/client', () => ({
  api: {
    getConfig: vi.fn().mockResolvedValue({}),
    updateConfig: vi.fn().mockResolvedValue(undefined),
  },
}));

const STORAGE_KEY = 'arcanum-appearance';
const CARD = '[data-repo-card="__sample__"]';

function renderSample(skin: SkinId) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify({ ...DEFAULT_APPEARANCE, skin }));
  return render(
    <DndProvider backend={HTML5Backend}>
      <AppearanceProvider>
        <SampleRepoCard />
      </AppearanceProvider>
    </DndProvider>,
  );
}

describe('SampleRepoCard', () => {
  afterEach(() => localStorage.clear());

  it('previews the Tarot card under the Tarot skin', () => {
    const { container } = renderSample('tarot');
    expect(container.querySelector(CARD)).toHaveAttribute('data-card-style', 'tarot');
    expect(container.querySelector('[data-testid="repo-sigil"]')).not.toBeNull();
  });

  it('previews the Ledger card under the Ledger skin', () => {
    const { container } = renderSample('ledger');
    expect(container.querySelector(CARD)).not.toHaveAttribute('data-card-style', 'tarot');
    expect(container.querySelector('[data-testid="repo-sigil"]')).toBeNull();
  });
});
