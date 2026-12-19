import { useEffect, useId, useRef } from 'react'

import { createPortal } from 'react-dom'
import { X } from 'lucide-react'

let lockCount = 0
const modalStack = []

function lockScroll() {
  if (lockCount === 0) {
    const scrollbar = window.innerWidth - document.documentElement.clientWidth
    document.body.dataset.scrollLock = 'true'
    document.body.style.overflow = 'hidden'
    if (scrollbar > 0) document.body.style.paddingRight = `${scrollbar}px`
  }
  lockCount += 1
}

function unlockScroll() {
  lockCount = Math.max(0, lockCount - 1)
  if (lockCount === 0) {
    delete document.body.dataset.scrollLock
    document.body.style.overflow = ''
    document.body.style.paddingRight = ''
  }
}

const FOCUSABLE = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(',')

export default function Modal({
  open,
  onClose,
  title,
  description,
  children,
  footer,
  size = 'md',
  variant = 'center',
  labelledBy,
}) {
  const panelRef = useRef(null)
  const restoreRef = useRef(null)
  const onCloseRef = useRef(onClose)
  const markerRef = useRef({})
  const autoId = useId()
  const titleId = labelledBy || `${autoId}-title`

  useEffect(() => {
    onCloseRef.current = onClose
  }, [onClose])

  useEffect(() => {
    if (!open) return undefined
    restoreRef.current = document.activeElement
    const marker = markerRef.current
    modalStack.push(marker)
    lockScroll()
    const timer = window.setTimeout(() => {
      const panel = panelRef.current
      if (!panel) return
      const preferred = panel.querySelector('[data-autofocus]')
      const focusable = panel.querySelectorAll(FOCUSABLE)
      if (preferred instanceof HTMLElement) preferred.focus()
      else if (focusable.length) focusable[0].focus()
      else panel.focus()
    }, 40)

    const onKeyDown = (event) => {
      if (modalStack[modalStack.length - 1] !== marker) return
      if (event.key === 'Escape') {
        event.preventDefault()
        onCloseRef.current?.()
        return
      }
      if (event.key !== 'Tab' || !panelRef.current) return
      const nodes = [...panelRef.current.querySelectorAll(FOCUSABLE)].filter(
        (node) => node.offsetParent !== null || node === document.activeElement,
      )
      if (!nodes.length) return
      const first = nodes[0]
      const last = nodes[nodes.length - 1]
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }
    document.addEventListener('keydown', onKeyDown)
    return () => {
      window.clearTimeout(timer)
      document.removeEventListener('keydown', onKeyDown)
      const index = modalStack.indexOf(marker)
      if (index >= 0) modalStack.splice(index, 1)
      unlockScroll()
      if (restoreRef.current instanceof HTMLElement) restoreRef.current.focus()
    }
  }, [open])

  if (!open) return null

  return createPortal(
    <div
      className={`modal-layer modal-${variant}${variant === 'sheet' ? ' modal-sheet' : ''}`}
      role="presentation"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose?.()
      }}
    >
      <div
        ref={panelRef}
        className={`modal-panel glass modal-panel-${size}${variant === 'sheet' ? ' sheet-panel' : ''}`}
        role="dialog"
        aria-modal="true"
        aria-labelledby={title ? titleId : undefined}
        aria-describedby={description ? `${autoId}-desc` : undefined}
        tabIndex={-1}
      >
        {title ? (
          <header className="modal-head">
            <div>
              <h2 id={titleId}>{title}</h2>
              {description ? <p id={`${autoId}-desc`}>{description}</p> : null}
            </div>
            <button className="icon-button ghost" type="button" onClick={onClose} aria-label="Tutup">
              <X size={18} />
            </button>
          </header>
        ) : (
          <button className="modal-close-float icon-button ghost" type="button" onClick={onClose} aria-label="Tutup">
            <X size={18} />
          </button>
        )}
        <div className="modal-body">{children}</div>
        {footer ? <footer className="modal-foot">{footer}</footer> : null}
      </div>
    </div>,
    document.body,
  )
}
