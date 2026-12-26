import { useAppearance } from '../context/AppearanceContext';
import { resolveSkin, type SkinDefinition } from './registry';

/** The active skin. */
export function useSkin(): SkinDefinition {
  const { appearance } = useAppearance();
  return resolveSkin(appearance.skin);
}
