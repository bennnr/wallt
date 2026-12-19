import { createContext, useCallback, useContext, useRef, useState } from 'react'
import Modal from '../components/Modal.jsx'

const ConfirmContext = createContext(null)

export function ConfirmProvider({ children }) {
  const [request, setRequest] = useState(null)
  const resolver = useRef(null)

  const confirm = useCallback((options) => {
    return new Promise((resolve) => {
      resolver.current = resolve
      setRequest({
        title: 'Konfirmasi',
        message: '',
        confirmLabel: 'Lanjutkan',
        cancelLabel: 'Batal',
        danger: false,
        ...options,
      })
    })
  }, [])

  const finish = useCallback((result) => {
    resolver.current?.(result)
    resolver.current = null
    setRequest(null)
  }, [])

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      <Modal
        open={Boolean(request)}
        onClose={() => finish(false)}
        title={request?.title}
        size="sm"
        footer={
          <>
            <button className="btn ghost" type="button" onClick={() => finish(false)}>
              {request?.cancelLabel}
            </button>
            <button
              className={`btn ${request?.danger ? 'danger' : 'primary'}`}
              type="button"
              onClick={() => finish(true)}
            >
              {request?.confirmLabel}
            </button>
          </>
        }
      >
        <p className="confirm-message">{request?.message}</p>
      </Modal>
    </ConfirmContext.Provider>
  )
}

export function useConfirm() {
  const value = useContext(ConfirmContext)
  if (!value) throw new Error('useConfirm must be used inside ConfirmProvider')
  return value
}
