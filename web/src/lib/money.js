export function toInteger(value) {
  const n = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(n)) return 0
  return Math.round(n)
}

export function formatRupiah(value) {
  const n = toInteger(value)
  const sign = n < 0 ? '-' : ''
  const digits = Math.abs(n).toLocaleString('id-ID', { maximumFractionDigits: 0 })
  return `${sign}Rp${digits}`
}

export function formatRupiahUnsigned(value) {
  return formatRupiah(Math.abs(toInteger(value)))
}

export function formatSignedRupiah(value, direction) {
  const n = Math.abs(toInteger(value))
  const prefix = direction === 'in' ? '+' : direction === 'out' ? '-' : n < 0 ? '-' : ''
  return `${prefix}${formatRupiah(n)}`
}

export function digitsOnly(value) {
  return String(value ?? '').replace(/\D/g, '').slice(0, 12)
}

export function digitsToAmount(digits) {
  if (!digits) return 0
  return Number.parseInt(digits, 10) || 0
}

export function formatDigits(digits) {
  const n = digitsToAmount(digits)
  if (!n) return ''
  return n.toLocaleString('id-ID', { maximumFractionDigits: 0 })
}

export function amountToDigits(value) {
  const n = toInteger(value)
  return n > 0 ? String(n) : ''
}

export function formatAxisMoney(value) {
  const n = Math.abs(toInteger(value))
  if (n >= 1_000_000_000) return `Rp${Math.round(n / 1_000_000_000)}M`
  if (n >= 1_000_000) return `Rp${Math.round(n / 1_000_000)}jt`
  if (n >= 1_000) return `Rp${Math.round(n / 1_000)}rb`
  return `Rp${n}`
}

export function formatNumber(value) {
  return toInteger(value).toLocaleString('id-ID', { maximumFractionDigits: 0 })
}

export function percentOf(part, total) {
  if (!total) return 0
  return Math.min(999, Math.max(0, Math.round((Number(part) / Number(total)) * 100)))
}

export function pctLabel(part, total) {
  if (!total) return '0%'
  return `${Math.round((Number(part) / Number(total)) * 100)}%`
}
