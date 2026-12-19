import { createContext, useCallback, useContext, useMemo, useRef, useState } from 'react'
import { CheckCircle2, Info, TriangleAlert, X } from 'lucide-react'

const ToastContext = createContext(null)
let nextId = 1

const ICONS = {
  success: CheckCircle2,
  error: TriangleAlert,
  info: Info,
}

export function ToastProvider({ children }) {
  const [toasts, setToasts] = useState([])
  const timers = useRef(new Map())

  const dismiss = useCallback((id) => {
    setToasts((list) => list.filter((toast) => toast.id !== id))
    const timer = timers.current.get(id)
    if (timer) clearTimeout(timer)
    timers.current.delete(id)
  }, [])

  const push = useCallback((message, kind = 'success', detail = '') => {
    const id = nextId++
    setToasts((list) => [...list.slice(-3), { id, message: String(message), kind, detail }])
    const timer = setTimeout(() => dismiss(id), kind === 'error' ? 6500 : 4200)
    timers.current.set(id, timer)
    return id
  }, [dismiss])

  const value = useMemo(() => ({ push, dismiss }), [push, dismiss])

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className="toast-viewport" aria-live="polite" aria-atomic="false">
        {toasts.map((toast) => {
          const Icon = ICONS[toast.kind] || Info
          return (
            <div key={toast.id} className={`toast toast-${toast.kind}`} role="status">
              <Icon size={18} aria-hidden="true" />
              <div className="toast-copy">
                <span>{toast.message}</span>
                {toast.detail ? <small>{toast.detail}</small> : null}
              </div>
              <button className="icon-button ghost" type="button" aria-label="Tutup notifikasi" onClick={() => dismiss(toast.id)}>
                <X size={15} />
              </button>
            </div>
          )
        })}
      </div>
    </ToastContext.Provider>
  )
}

export function useToast() {
  const value = useContext(ToastContext)
  if (!value) throw new Error('useToast must be used inside ToastProvider')
  return value
}
