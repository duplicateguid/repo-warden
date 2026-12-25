import { useState, useCallback } from 'react';
import { AlertTriangle } from 'lucide-react';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from './alert-dialog';

interface ConfirmDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  confirmLabel?: string;
  cancelLabel?: string;
  variant?: 'default' | 'destructive';
  onConfirm: () => void;
}

export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel = 'Confirm',
  cancelLabel = 'Cancel',
  variant = 'default',
  onConfirm,
}: Readonly<ConfirmDialogProps>) {
  const isDestructive = variant === 'destructive';

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent
        className={`
          bg-[var(--arc-bg-deep)] border shadow-2xl
          ${isDestructive
            ? 'border-red-900/60 shadow-red-950/20'
            : 'border-[var(--arc-border)]'
          }
        `}
      >
        <AlertDialogHeader>
          <AlertDialogTitle className={`flex items-center gap-2 text-base font-semibold ${isDestructive ? 'text-red-400' : 'text-[var(--arc-text-primary)]'}`}>
            {isDestructive && <AlertTriangle className="w-5 h-5 text-red-500 shrink-0" />}
            {title}
          </AlertDialogTitle>
          <AlertDialogDescription className="text-sm text-[var(--arc-text-secondary)]">
            {description}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel
            className="bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)] border-[var(--arc-border)] hover:bg-[var(--arc-border)] hover:text-[var(--arc-text-primary)]"
          >
            {cancelLabel}
          </AlertDialogCancel>
          <AlertDialogAction
            onClick={onConfirm}
            className={
              isDestructive
                ? 'bg-red-600 text-white hover:bg-red-700 focus-visible:ring-red-600/20'
                : 'bg-[var(--arc-accent-blue)] text-[var(--arc-bg-deep)] hover:bg-[var(--arc-accent-blue)]/90'
            }
          >
            {confirmLabel}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

/**
 * Hook for imperative confirm dialog usage.
 *
 * Usage:
 *   const [confirmDialog, confirm] = useConfirmDialog();
 *   // ...
 *   const ok = await confirm({ title: '...', description: '...' });
 *   if (ok) { doThing(); }
 *   // Render {confirmDialog} somewhere in JSX
 */
export function useConfirmDialog() {
  const [state, setState] = useState<{
    open: boolean;
    props: Omit<ConfirmDialogProps, 'open' | 'onOpenChange' | 'onConfirm'>;
    resolve: ((value: boolean) => void) | null;
  }>({
    open: false,
    props: { title: '', description: '' },
    resolve: null,
  });

  const confirm = useCallback(
    (props: Omit<ConfirmDialogProps, 'open' | 'onOpenChange' | 'onConfirm'>) => {
      return new Promise<boolean>((resolve) => {
        setState({ open: true, props, resolve });
      });
    },
    [],
  );

  const handleOpenChange = useCallback((open: boolean) => {
    if (!open) {
      state.resolve?.(false);
      setState((prev) => ({ ...prev, open: false, resolve: null }));
    }
  }, [state.resolve]);

  const handleConfirm = useCallback(() => {
    state.resolve?.(true);
    setState((prev) => ({ ...prev, open: false, resolve: null }));
  }, [state.resolve]);

  const dialog = (
    <ConfirmDialog
      open={state.open}
      onOpenChange={handleOpenChange}
      onConfirm={handleConfirm}
      {...state.props}
    />
  );

  return [dialog, confirm] as const;
}
