import { useState, useEffect } from 'react';
import { GitMerge, Upload, Loader2, AlertTriangle } from 'lucide-react';
import { toast } from 'sonner';
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogFooter } from '@loom/ui/dialog';
import { api } from '../api/client';
import type { Repository } from './RepoCard';
import { errorMessage } from '../lib/errorMessage';

interface AmendDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  repo: Repository | null;
  onSuccess: () => void;
}

export function AmendDialog({ open, onOpenChange, repo, onSuccess }: Readonly<AmendDialogProps>) {
  const [lastMessage, setLastMessage] = useState('');
  const [newMessage, setNewMessage] = useState('');
  const [loading, setLoading] = useState(false);
  const [fetching, setFetching] = useState(false);
  const [pushEnabled, setPushEnabled] = useState(true);

  useEffect(() => {
    if (!open || !repo) return;
    setFetching(true);
    setNewMessage('');
    api.getLastCommit(repo.id)
      .then(({ message }) => {
        setLastMessage(message);
        setNewMessage(message);
      })
      .catch(() => setLastMessage('(could not load)'))
      .finally(() => setFetching(false));
  }, [open, repo]);

  const handleAmend = async () => {
    if (!repo) return;
    setLoading(true);
    try {
      const messageToSend = newMessage === lastMessage ? '' : newMessage;
      await api.amendRepo(repo.id, { push: pushEnabled, message: messageToSend });
      onOpenChange(false);
      onSuccess();
    } catch (err) {
      toast.error(`Failed to amend ${repo.name}: ${errorMessage(err)}`, { duration: Infinity });
    } finally {
      setLoading(false);
    }
  };

  if (!repo) return null;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg bg-[var(--arc-bg-deep)] border-[var(--arc-border)] text-[var(--arc-text-primary)] gap-4">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2 text-[var(--arc-text-primary)]">
            <GitMerge className="w-5 h-5 text-[var(--arc-accent-gold)]" />
            Amend & Push — {repo.name}
          </DialogTitle>
        </DialogHeader>

        <div className="space-y-4">
          {/* Repo info summary */}
          <div className="flex flex-wrap gap-3 text-xs">
            <div className="flex items-center gap-1.5 px-2 py-1 rounded bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)]">
              <span className="text-[var(--arc-accent-blue)]">Branch:</span> {repo.branch}
            </div>
            {repo.uncommittedChanges > 0 && (
              <div className="flex items-center gap-1.5 px-2 py-1 rounded bg-[var(--arc-accent-gold)]/10 text-[var(--arc-accent-gold)] border border-[var(--arc-accent-gold)]/20">
                {repo.uncommittedChanges} uncommitted changes
              </div>
            )}
            {repo.ahead > 0 && (
              <div className="flex items-center gap-1.5 px-2 py-1 rounded bg-[var(--arc-accent-cyan)]/10 text-[var(--arc-accent-cyan)] border border-[var(--arc-accent-cyan)]/20">
                <Upload className="w-3 h-3" /> {repo.ahead} ahead
              </div>
            )}
          </div>

          {/* Commit message */}
          <div className="space-y-2">
            <label htmlFor="amend-commit-message" className="text-sm font-medium text-[var(--arc-text-secondary)]">Commit message</label>
            {fetching ? (
              <div className="flex items-center gap-2 text-xs text-[var(--arc-text-muted)]">
                <Loader2 className="w-3 h-3 animate-spin" /> Loading...
              </div>
            ) : (
              <textarea
                id="amend-commit-message"
                value={newMessage}
                onChange={(e) => setNewMessage(e.target.value)}
                rows={2}
                className="w-full px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] text-[var(--arc-text-primary)] placeholder-[var(--arc-text-muted)] focus:outline-none focus:border-[var(--arc-accent-gold)] focus:ring-1 focus:ring-[var(--arc-accent-gold)]/30 transition-colors text-sm font-mono resize-none"
                placeholder="Leave unchanged to keep existing message"
              />
            )}
            <p className="text-xs text-[var(--arc-text-muted)]">Edit to change the commit message, or leave as-is to keep the original</p>
          </div>

          {/* Push toggle */}
          <div className="flex items-center justify-between p-3 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)]/50">
            <div>
              <p className="text-sm text-[var(--arc-text-secondary)]">Force push after amending</p>
              <p className="text-xs text-[var(--arc-text-muted)]">Uses --force-with-lease (safe)</p>
            </div>
            <button
              onClick={() => setPushEnabled(!pushEnabled)}
              className={`px-3 py-1 rounded text-xs font-medium transition-colors ${
                pushEnabled
                  ? 'bg-[var(--arc-accent-cyan)]/20 text-[var(--arc-accent-cyan)] border border-[var(--arc-accent-cyan)]/30'
                  : 'bg-[var(--arc-bg-hover)] text-[var(--arc-text-muted)] border border-[var(--arc-border)]'
              }`}
            >
              {pushEnabled ? 'Enabled' : 'Disabled'}
            </button>
          </div>

          {/* Warning */}
          <div className="flex items-start gap-2 p-2.5 rounded-md bg-[var(--arc-accent-gold)]/10 border border-[var(--arc-accent-gold)]/20">
            <AlertTriangle className="w-4 h-4 text-[var(--arc-accent-gold)] shrink-0 mt-0.5" />
            <p className="text-xs text-[var(--arc-accent-gold)]/80">This rewrites history. Only amend commits that haven't been shared with others.</p>
          </div>
        </div>

        <DialogFooter>
          <button
            onClick={() => onOpenChange(false)}
            className="px-4 py-2 rounded-md bg-[var(--arc-bg-hover)] text-[var(--arc-text-primary)] hover:bg-[var(--arc-border)] transition-colors text-sm"
          >
            Cancel
          </button>
          <button
            onClick={handleAmend}
            disabled={loading || fetching}
            className="flex items-center gap-2 px-4 py-2 rounded-md bg-[var(--arc-accent-gold)]/20 text-[var(--arc-accent-gold)] hover:bg-[var(--arc-accent-gold)]/30 border border-[var(--arc-accent-gold)]/30 transition-colors text-sm font-medium disabled:opacity-50"
          >
            {loading ? (
              <Loader2 className="w-4 h-4 animate-spin" />
            ) : (
              <GitMerge className="w-4 h-4" />
            )}
            {pushEnabled ? 'Amend & Push' : 'Amend'}
          </button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
