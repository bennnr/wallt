import {
  addDays,
  addMonths,
  differenceInCalendarDays,
  eachDayOfInterval,
  endOfMonth,
  endOfWeek,
  format,
  isValid,
  parseISO,
  startOfMonth,
  startOfWeek,
} from 'date-fns'

export const MONTHS_ID = [
  'Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni',
  'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember',
]

export const MONTHS_SHORT_ID = [
  'Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun',
  'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des',
]

export const DAYS_ID = ['Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu', 'Minggu']
export const DAYS_SHORT_ID = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min']

export function localISO(date = new Date()) {
  return format(date, 'yyyy-MM-dd')
}

export function todayISO() {
  return localISO(new Date())
}

export function currentMonth() {
  return format(new Date(), 'yyyy-MM')
}

export function isDateKey(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(String(value ?? ''))) return false
  return isValid(parseISO(value))
}

export function dateFromKey(value) {
  return parseISO(`${value}T00:00:00`)
}

export function safeDate(value, fallback = new Date()) {
  const d = typeof value === 'string' ? parseISO(value) : value
  return d instanceof Date && isValid(d) ? d : fallback
}

export function monthKey(date = new Date()) {
  return format(date, 'yyyy-MM')
}

export function monthLabel(month, { long = true, year = true } = {}) {
  if (!/^\d{4}-\d{2}$/.test(String(month ?? ''))) return String(month ?? '')
  const [y, m] = month.split('-').map(Number)
  const name = (long ? MONTHS_ID : MONTHS_SHORT_ID)[m - 1] ?? month
  return year ? `${name} ${y}` : name
}

export function monthShortLabel(month) {
  return monthLabel(month, { long: false })
}

export function shiftMonth(month, delta) {
  const [y, m] = String(month).split('-').map(Number)
  return format(addMonths(new Date(y, m - 1, 1), delta), 'yyyy-MM')
}

export function monthStartISO(month) {
  const [y, m] = String(month).split('-').map(Number)
  return format(startOfMonth(new Date(y, m - 1, 1)), 'yyyy-MM-dd')
}

export function monthEndISO(month) {
  const [y, m] = String(month).split('-').map(Number)
  return format(endOfMonth(new Date(y, m - 1, 1)), 'yyyy-MM-dd')
}

export function formatDay(value, opts = {}) {
  const d = safeDate(value)
  if (!isValid(d)) return String(value ?? '')
  const month = opts.shortMonth ? MONTHS_SHORT_ID[d.getMonth()] : MONTHS_ID[d.getMonth()]
  const weekday = opts.weekday ? `${DAYS_ID[(d.getDay() + 6) % 7]}, ` : ''
  return `${weekday}${opts.dayOnly ? '' : `${d.getDate()} ${month}${opts.year === false ? '' : ` ${d.getFullYear()}`}`}`
}

export function formatShortDay(value) {
  const d = safeDate(value)
  return `${d.getDate()} ${MONTHS_SHORT_ID[d.getMonth()]}`
}

export function formatFullDay(value) {
  const d = safeDate(value)
  return `${DAYS_ID[(d.getDay() + 6) % 7]}, ${d.getDate()} ${MONTHS_ID[d.getMonth()]} ${d.getFullYear()}`
}

export function formatTimestamp(value) {
  if (!value) return ''
  const d = safeDate(value, null)
  if (!d) return String(value)
  const time = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  return `${d.getDate()} ${MONTHS_SHORT_ID[d.getMonth()]} ${d.getFullYear()}, ${time}`
}

export function calendarGrid(month) {
  const [y, m] = String(month).split('-').map(Number)
  const first = new Date(y, m - 1, 1)
  const start = startOfWeek(first, { weekStartsOn: 1 })
  const end = endOfWeek(endOfMonth(first), { weekStartsOn: 1 })
  return eachDayOfInterval({ start, end }).map((date) => ({
    date,
    key: localISO(date),
    day: date.getDate(),
    inMonth: date.getMonth() === m - 1,
    isToday: localISO(date) === todayISO(),
  }))
}

export function dayRangeISO(month) {
  return { from: monthStartISO(month), to: monthEndISO(month) }
}

export function dueDateForMonth(month, dueDay) {
  const [y, m] = String(month).split('-').map(Number)
  const last = new Date(y, m, 0).getDate()
  const day = Math.min(Math.max(Number(dueDay) || 1, 1), last)
  return format(new Date(y, m - 1, day), 'yyyy-MM-dd')
}

export function nextDueLabel(bill, from = new Date()) {
  const day = Math.max(1, Math.min(31, Number(bill?.due_day) || 1))
  const recurrence = bill?.recurrence || 'monthly'
  if (recurrence === 'once') {
    return bill?.due_date ? `Sekali · ${formatShortDay(bill.due_date)}` : 'Sekali'
  }
  if (recurrence === 'weekly') {
    const target = addDays(from, 0)
    return `Mingguan · hari ${(day % 7) + 1}`
  }
  if (recurrence === 'yearly') {
    return `Tahunan · ${day} ${MONTHS_SHORT_ID[(Number(bill?.due_month) || from.getMonth() + 1) - 1]}`
  }
  const thisMonth = new Date(from.getFullYear(), from.getMonth(), Math.min(day, new Date(from.getFullYear(), from.getMonth() + 1, 0).getDate()))
  const target = thisMonth < from ? addMonths(thisMonth, 1) : thisMonth
  const diff = differenceInCalendarDays(target, from)
  if (diff === 0) return 'Jatuh tempo hari ini'
  if (diff === 1) return `Besok · ${target.getDate()} ${MONTHS_SHORT_ID[target.getMonth()]}`
  return `Berikutnya ${target.getDate()} ${MONTHS_SHORT_ID[target.getMonth()]}`
}

export function weekLabel(index) {
  const starts = [1, 8, 15, 22, 29]
  if (index >= 1 && index <= 5) {
    const start = starts[index - 1]
    return `${start}-${start + 6}`
  }
  return `M${index}`
}

export function groupByDate(items, getDate = (item) => item.date) {
  const map = new Map()
  for (const item of items) {
    const key = getDate(item) || 'unknown'
    if (!map.has(key)) map.set(key, [])
    map.get(key).push(item)
  }
  return [...map.entries()]
    .sort(([a], [b]) => String(b).localeCompare(String(a)))
    .map(([date, entries]) => ({ date, items: entries }))
}

export function daysUntil(dateISO) {
  return differenceInCalendarDays(parseISO(dateISO), new Date(new Date().toDateString()))
}

export function weekdayShort(dateISO) {
  const d = safeDate(dateISO)
  return DAYS_SHORT_ID[(d.getDay() + 6) % 7]
}
