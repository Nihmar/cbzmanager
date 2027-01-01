// onBack runs something when the back gesture of a phone is made, instead of
// leaving the page. It gives back what ends the watch. Browsers without it just
// leave the page.
const watched = []
export function onBack(run) {
  watched.push(run)
  const watcher = globalThis.CloseWatcher && new CloseWatcher()
  if (watcher) watcher.onclose = run
  return () => {
    const i = watched.lastIndexOf(run)
    if (i >= 0) watched.splice(i, 1)
    watcher?.destroy()
  }
}

// The Android app asks here first: it gets the gesture instead of the browser.
// The answer is whether something was closed.
globalThis.goBack = () => {
  const dialog = [...document.querySelectorAll('dialog[open]')].at(-1)
  if (dialog) dialog.close()
  else if (watched.length) watched.at(-1)()
  else return false
  return true
}
