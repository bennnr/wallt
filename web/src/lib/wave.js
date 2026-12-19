import { flushSync } from 'react-dom'

function prefersReducedMotion() {
  return typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
}

export function canWave() {
  return typeof document !== 'undefined' && typeof document.startViewTransition === 'function' && !prefersReducedMotion()
}

export function withWave(update) {
  if (!canWave()) {
    update()
    return
  }
  document.startViewTransition(() => {
    flushSync(update)
  })
}
