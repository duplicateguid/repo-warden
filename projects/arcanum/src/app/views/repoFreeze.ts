export function withMembership(set: Set<string>, id: string, member: boolean): Set<string> {
  const next = new Set(set);
  if (member) next.add(id);
  else next.delete(id);
  return next;
}

export interface FreezeToggle { repoId: string; member: boolean }

export function removePending(pending: FreezeToggle[], toggle: FreezeToggle): void {
  const idx = pending.indexOf(toggle);
  if (idx >= 0) pending.splice(idx, 1);
}

/** Confirmed server set with the still-pending toggles re-applied in order. */
export function reconcileFrozen(confirmed: Set<string>, pending: FreezeToggle[]): Set<string> {
  return pending.reduce((acc, t) => withMembership(acc, t.repoId, t.member), new Set(confirmed));
}
