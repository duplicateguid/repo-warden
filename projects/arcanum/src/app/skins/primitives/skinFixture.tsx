/** Test helper: render under a chosen skin. */
import { render } from '@testing-library/react';
import type { ReactNode } from 'react';
import { AppearanceProvider } from '../../context/AppearanceContext';
import { DEFAULT_APPEARANCE } from '../../lib/fonts';
import type { SkinId } from '../registry';

export function renderUnderSkin(skin: SkinId, ui: ReactNode) {
  localStorage.setItem('arcanum-appearance', JSON.stringify({ ...DEFAULT_APPEARANCE, skin }));
  return render(<AppearanceProvider>{ui}</AppearanceProvider>);
}
