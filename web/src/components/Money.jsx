import { formatRupiah, toInteger } from '../lib/money.js'

export default function Money({ value, className = '', signed = false, tone = 'neutral', prefix = '' }) {
  const n = toInteger(value)
  const resolvedTone = tone === 'auto' ? (n > 0 ? 'positive' : n < 0 ? 'negative' : 'neutral') : tone
  const sign = signed && n > 0 ? '+' : ''
  return (
    <span className={`money ${resolvedTone !== 'neutral' ? `money-${resolvedTone}` : ''} ${className}`.trim()}>
      {prefix}
      {sign}
      {formatRupiah(n)}
    </span>
  )
}

export function Delta({ value, tone = 'auto' }) {
  return <Money value={value} signed tone={tone} className="money-delta" />
}
