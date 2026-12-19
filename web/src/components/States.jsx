import { CircleAlert, RefreshCw } from 'lucide-react'

export function EmptyState({ icon: Icon, title, message, action = null, compact = false }) {
  return (
    <div className={`empty-state${compact ? ' compact' : ''}`}>
      {Icon ? (
        <span className="empty-icon">
          <Icon size={22} aria-hidden="true" />
        </span>
      ) : null}
      <strong>{title}</strong>
      {message ? <p>{message}</p> : null}
      {action}
    </div>
  )
}

export function ErrorState({ message, onRetry, compact = false }) {
  return (
    <div className={`error-state glass${compact ? ' compact' : ''}`} role="alert">
      <span className="error-icon">
        <CircleAlert size={20} aria-hidden="true" />
      </span>
      <div>
        <strong>Gagal memuat data</strong>
        <p>{message || 'Periksa koneksi ke server lalu coba lagi.'}</p>
      </div>
      {onRetry ? (
        <button className="btn ghost sm" type="button" onClick={onRetry}>
          <RefreshCw size={14} /> Coba lagi
        </button>
      ) : null}
    </div>
  )
}
