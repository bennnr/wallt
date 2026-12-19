import { useEffect, useId, useRef, useState } from 'react'
import { ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react'
import { currentMonth, monthLabel } from '../lib/dates.js'

const SHORT = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']

function parse(month) {
  const match = /^(\d{4})-(\d{2})$/.exec(String(month || ''))
  if (!match) return null
  return { year: Number(match[1]), month: Number(match[2]) }
}

function key(year, month) {
  return `${year}-${String(month).padStart(2, '0')}`
}

export default function MonthPicker({ value, onChange, max, min, variant = 'inline', label = 'Pilih bulan', className = '' }) {
  const [open, setOpen] = useState(false)
  const [alignEnd, setAlignEnd] = useState(false)
  const selected = parse(value) || parse(currentMonth())
  const [year, setYear] = useState(selected.year)
  const rootRef = useRef(null)
  const popId = useId()
  const today = currentMonth()

  useEffect(() => {
    if (!open) return undefined
    const onPointer = (event) => {
      if (!rootRef.current?.contains(event.target)) setOpen(false)
    }
    const onKey = (event) => {
      if (event.key === 'Escape') {
        setOpen(false)
        rootRef.current?.querySelector('.month-picker-trigger')?.focus()
      }
    }
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('pointerdown', onPointer)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

  const toggle = () => {
    if (!open) {
      setYear(selected.year)
      const rect = rootRef.current?.getBoundingClientRect()
      setAlignEnd(Boolean(rect && rect.left + 284 > window.innerWidth))
    }
    setOpen((current) => !current)
  }

  const pick = (month) => {
    onChange(key(year, month))
    setOpen(false)
  }

  const outOfRange = (candidate) => (max && candidate > max) || (min && candidate < min)
  const canPrevYear = !min || key(year - 1, 12) >= min
  const canNextYear = !max || key(year + 1, 1) <= max

  return (
    <div className={`month-picker ${variant} ${className}`.trim()} ref={rootRef}>
      <button
        type="button"
        className="month-picker-trigger"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? popId : undefined}
        aria-label={`${label}: ${monthLabel(value)}`}
        onClick={toggle}
      >
        <span>{monthLabel(value)}</span>
        <ChevronDown size={16} aria-hidden="true" />
      </button>
      {open ? (
        <div className={`month-picker-pop${alignEnd ? ' align-end' : ''}`} id={popId} role="dialog" aria-label={label}>
          <div className="month-picker-head">
            <button className="icon-button" type="button" aria-label="Tahun sebelumnya" disabled={!canPrevYear} onClick={() => setYear(year - 1)}>
              <ChevronLeft size={18} />
            </button>
            <strong>{year}</strong>
            <button className="icon-button" type="button" aria-label="Tahun berikutnya" disabled={!canNextYear} onClick={() => setYear(year + 1)}>
              <ChevronRight size={18} />
            </button>
          </div>
          <div className="month-grid">
            {SHORT.map((name, index) => {
              const candidate = key(year, index + 1)
              const isSelected = candidate === value
              return (
                <button
                  key={name}
                  type="button"
                  className={`month-cell${candidate === today ? ' current' : ''}`}
                  aria-pressed={isSelected}
                  aria-label={monthLabel(candidate)}
                  disabled={outOfRange(candidate)}
                  onClick={() => pick(index + 1)}
                  autoFocus={isSelected}
                >
                  {name}
                </button>
              )
            })}
          </div>
          {value !== today && !outOfRange(today) ? (
            <div className="month-picker-foot">
              <button className="btn ghost sm" type="button" onClick={() => { onChange(today); setOpen(false) }}>
                Bulan ini
              </button>
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}
