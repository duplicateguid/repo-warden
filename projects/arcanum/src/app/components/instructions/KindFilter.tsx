import { SkinSlot } from '../../skins/SkinSlot';
import type { InstructionKindFilterProps } from '../../views/familiars/useInstructions';

/** The cards that show one kind of finding, drawn by the active skin. */
export function KindFilter(props: Readonly<InstructionKindFilterProps>) {
  return <SkinSlot name="instructionKindFilter" {...props} />;
}
