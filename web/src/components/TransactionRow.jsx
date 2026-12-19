import { ArrowLeftRight, Paperclip, PiggyBank, Trash2 } from 'lucide-react'
import Money from './Money.jsx'
import { formatShortDay } from '../lib/dates.js'
import { categoryColor, categoryIcon } from '../lib/visuals.jsx'

const TONE = {
  expense: 'negative',
  income: 'positive',
  transfer: 'neutral',
  saving: 'accent',
  bill: 'negative',
}

export default function TransactionRow({
  transaction,
  onSelect,
  selected = false,
  selectable = false,
  onToggle,
  showDate = false,
  compact = false,
  onDelete,
}) {
  const category = transaction.category
  const Icon = transaction.type === 'transfer' ? ArrowLeftRight : transaction.type === 'saving' ? PiggyBank : categoryIcon(category)
  const color = category ? categoryColor(category) : '#93c5fd'
  const amount = Number(transaction.amount) || 0
  const direction = transaction.type === 'income' ? 1 : transaction.type === 'transfer' || transaction.type === 'saving' ? 0 : -1
  const title = transaction.note || transaction.merchant || category?.name || (transaction.type === 'transfer' ? 'Transfer' : 'Transaksi')
  const accountLabel = transaction.type === 'transfer' || transaction.type === 'saving'
    ? `${transaction.account?.name || 'Akun'} → ${transaction.to_account?.name || 'Tujuan'}`
    : transaction.account?.name || ''

  return (
    <div className={`tx-row${selected ? ' selected' : ''}${compact ? ' compact' : ''}`}>
      {selectable ? (
        <label className="checkbox-wrap">
          <input
            type="checkbox"
            checked={selected}
            onChange={(event) => onToggle?.(transaction, event.target.checked)}
            aria-label={`Pilih ${title}`}
          />
          <span className="checkbox-mark" aria-hidden="true" />
        </label>
      ) : null}
      <button className="tx-row-main" type="button" onClick={() => onSelect?.(transaction)}>
        <span className="tx-icon" style={{ '--tx-color': color }} aria-hidden="true">
          <Icon size={17} />
        </span>
        <span className="tx-copy">
          <span className="tx-title">
            {title}
            {transaction.attachment ? <Paperclip size={12} className="tx-paperclip" /> : null}
          </span>
          <span className="tx-meta">
            {showDate ? <span>{formatShortDay(transaction.date)}</span> : null}
            {accountLabel ? <span>{accountLabel}</span> : null}
            {category ? <span>{category.name}</span> : null}
            {transaction.type !== 'expense' && transaction.type !== 'income' ? (
              <span className="tx-type-tag">{transaction.type}</span>
            ) : null}
          </span>
        </span>
        <span className={`tx-amount ${TONE[transaction.type] || ''}`}>
          {direction !== 0 ? <span className="tx-sign">{direction > 0 ? '+' : '−'}</span> : null}
          <Money value={amount} tone="neutral" />
        </span>
      </button>
      {onDelete ? (
        <button
          className="icon-button ghost tx-delete"
          type="button"
          onClick={() => onDelete(transaction)}
          aria-label={`Hapus ${title}`}
          title="Hapus transaksi"
        >
          <Trash2 size={15} />
        </button>
      ) : null}
    </div>
  )
}
