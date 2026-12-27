/** What to say once a window of the named terminal emulator has opened. */
export function openedWindow(terminal = 'terminal'): string {
  const article = /^[aeiou]/i.test(terminal) ? 'an' : 'a';
  return `Opened ${article} ${terminal} window`;
}
