// Package proposal keeps proposed changes to instruction files, and writes the
// ones the user approves. It is the only code of Arcanum that itself writes an
// instruction file, and Store.Apply and Store.Undo are its only ways to do so.
// Programs that Arcanum starts can write them too, outside these rules. Examples
// are an agent session that the user steers in a terminal, a setup install of the
// playbook, whose own script links rules into Claude's directory (ADR 033), the
// agent of a rebase assist, and the git commands of a sync.
//
// Whatever makes a proposal (an agent's pass, a fixed fix) hands a Draft to
// Store.Create. The draft names files by the ID they have in the instructions
// report, or by one of the fixed Places for a new file, and says for each which
// text it replaces with HashOf. Nothing is written until the user approves.
//
// The package holds these rules, each covered by tests of the same name:
//
//   - W-1, only known places: a file the current report lists, or a new file at a
//     Place. A file whose own path is that of a tool's settings, hook, skill,
//     agent, command or memory, or is in .git, is refused, by whatever spelling the
//     file system takes for the names. So is one that is elsewhere, if its
//     repository is inside a user's tool directory that has it as one of those, or
//     if a link leads to it from there or from .claude, .github or .agents at the
//     root of its own repository. Of a repository's own, links at any depth are
//     followed, with no exceptions: see project.go and walk.go. Of a user's tool
//     directory only those that protected.go names are, by their paths. A file
//     reached by a deeper one of these, by one that goes through a missing directory
//     or is spelled in another case, from another directory or from another
//     repository can be written. ADR 032 lists these limits. See names.go, spelling.go and Env.
//   - W-2, the file that really changes is checked: links are followed again at
//     each step, and the end of them has to be inside the repository, or for the
//     user's files inside a tool's directory or, by a link, a tracked repository.
//     The write then goes through handles of the directories that were checked,
//     none of which is reached by a link. Create stores the file and the root it
//     is in, and Apply and Undo refuse if either is another one by then. Undo
//     alone takes another spelling of the same one, as after a rename that only
//     changes the case. See resolve.go, spot.go and plan.go.
//   - W-3, nothing stale is written: every file has to hold the text the proposal
//     was made for. If one does not, none is written; if a write fails, those
//     made before it are taken back, though a directory made for a new one stays.
//     Two changes to one file are refused. See plan.go.
//   - W-4, every write can be undone: the old text is copied under Arcanum's own
//     directory first, and Undo puts it back. Undo does not ask that the file is
//     still in the report, which one that was removed cannot be; all the other
//     checks of W-1 and W-2 hold. A proposal never removes a symlink: Create and
//     Apply refuse a removal whose name is one, since undoing it could not be
//     made reliable. See copies.go. The temporary file that a new text is written
//     under has the permissions of the target, and a name by which a later Apply
//     or Undo removes what a crash left.
//   - W-5, the Risk rule looks at the proposed text, whenever it is shown.
//   - W-6, a write in a repository's checkout holds that repository, through
//     Env.Hold, and is left uncommitted.
//   - W-7, bounded: MaxChanges files of MaxFileBytes, and MaxStored proposals. To
//     make room, the discarded ones go first, then the undone, then the open, then
//     the applied, and the unfinished ones last, each the oldest first. Undo ends
//     with a deleted one, so Store.UndoLost says which applied or unfinished ones
//     went. See evict.go and lost.go.
//
// A file that is replaced keeps its permission bits, but none of its extended
// attributes, and a POSIX ACL is one. The group bits of a file with an ACL are
// the ACL's mask, so the new file can give its group more than the old one did,
// and it no longer names the users and groups that the ACL named.
//
// What is left is the instant between the last look at a file and the rename that
// replaces it. A program that saves the file in that instant loses its change to
// the new text, since there is no lock that editors keep to. The rename follows no
// link and stays in the directory that was checked, so a link put there in that
// instant is not written through, and one put where a file is being removed is
// removed itself, and not what it leads to. If the directory itself is moved in that instant,
// the file in it is written where it went.
//
// How long a proposal waits is said in lifecycle.go: a fix with no agent is a preview,
// of which there is one at most, an agent's draft waits until its files change or
// another takes its place, and only what was written stays after that.
//
// Entry points: Writable, NewStore, Store.Create, Store.Fix, Store.List, Store.Detail,
// Store.Apply, Store.Undo, Store.Discard, Store.Tidy, Store.Dropped, Store.DismissDropped
// and Store.UndoLost.
package proposal
