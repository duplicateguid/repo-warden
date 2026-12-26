import { Suspense, type ComponentType, type ReactNode } from 'react';
import { resolveSlot } from './registry';
import type { SlotName, SlotProps } from './slots';
import { useSkin } from './useSkin';

/** `name` and `fallback` are reserved: no slot's props may use them. */
export type SkinSlotComponentProps<N extends SlotName> = SlotProps[N] & {
  name: N;
  /** Shown while the presenter's code loads. */
  fallback?: ReactNode;
};

/** Render the active skin's presenter for a slot, loading its code on first use. */
export function SkinSlot<N extends SlotName>({ name, fallback = null, ...props }: SkinSlotComponentProps<N>) {
  const Presenter = resolveSlot(useSkin(), name) as unknown as ComponentType<object>;
  return (
    <Suspense fallback={fallback}>
      <Presenter {...props} />
    </Suspense>
  );
}
