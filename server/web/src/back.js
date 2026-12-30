// onBack runs something when the back gesture of a phone is made, instead of
// leaving the page. It gives back what ends the watch. Browsers without it just
// leave the page.
export function onBack(run) {
  if (!globalThis.CloseWatcher) return () => {}
  const watcher = new CloseWatcher()
  watcher.onclose = run
  return () => watcher.destroy()
}
