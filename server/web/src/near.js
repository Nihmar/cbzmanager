// near runs something once an element comes close to what is on screen. Long
// lists fill their rows this way: building a thousand at once stops a phone for
// more than a second.
const waiting = new WeakMap()
let observer

export const near = (run) => (el) => {
  observer ??= new IntersectionObserver((entries) => {
    for (const { isIntersecting, target } of entries) {
      if (!isIntersecting) continue
      observer.unobserve(target)
      waiting.get(target)()
    }
  }, { rootMargin: '100% 0px' })
  waiting.set(el, run)
  observer.observe(el)
  return () => observer.unobserve(el)
}
