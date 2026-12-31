import { useState, type MouseEvent } from 'react';
import { SquarePen } from 'lucide-react';
import { toast } from 'sonner';
import { cn } from '@loom/utils';
import type { EditorResponse } from '../api/client';
import { accentAction } from '../lib/controls';
import { errorMessage } from '../lib/errorMessage';

export const OPEN_IN_EDITOR_LABEL = 'Open in editor';

export interface OpenInEditorButtonProps {
  /** Sends the request, such as `() => api.openRepoInEditor(id)`. */
  open: () => Promise<EditorResponse>;
  /** What the button acts on, to tell several buttons apart by name. */
  target?: string;
  /** Leaves out the visible label; the name and tooltip keep it. */
  iconOnly?: boolean;
  /** Replaces the default look. */
  className?: string;
  /** Replaces the icon's default size. */
  iconClassName?: string;
  /** Why there is nothing to open; disables the button and is its tooltip then. */
  unavailable?: string;
}

/** Opens something in the user's editor, saying so or why not. */
export function OpenInEditorButton({ open, target, iconOnly = false, className, iconClassName, unavailable }: Readonly<OpenInEditorButtonProps>) {
  const [opening, setOpening] = useState(false);

  const handleClick = async (event: MouseEvent) => {
    // The button may sit on a row or card that reacts to clicks itself.
    event.stopPropagation();
    setOpening(true);
    try {
      const { editor } = await open();
      toast.success(`Opened in ${editor}`);
    } catch (err) {
      toast.error(`Failed to open in editor: ${errorMessage(err)}`);
    } finally {
      setOpening(false);
    }
  };

  return (
    <button
      type="button"
      onClick={(event) => void handleClick(event)}
      disabled={opening || Boolean(unavailable)}
      title={unavailable || OPEN_IN_EDITOR_LABEL}
      aria-label={target ? `${OPEN_IN_EDITOR_LABEL}: ${target}` : OPEN_IN_EDITOR_LABEL}
      className={className ?? accentAction('cyan', 'sm')}
    >
      <SquarePen className={cn('w-3.5 h-3.5 shrink-0', iconClassName)} />
      {!iconOnly && OPEN_IN_EDITOR_LABEL}
    </button>
  );
}
