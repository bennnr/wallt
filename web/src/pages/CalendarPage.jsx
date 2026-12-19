import { useCallback, useEffect, useMemo, useState } from 'react'
import { ChevronLeft, ChevronRight, CircleDot, NotebookPen, Plus, RefreshCw, ReceiptText } from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import Modal from '../components/Modal.jsx'
import TransactionRow from '../components/TransactionRow.jsx'
import TransactionSheet from '../components/TransactionSheet.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { Skeleton } from '../components/Skeleton.jsx'
import { useToast } from '../context/ToastContext.jsx'
import { api, errorMessage } from '../lib/api.js'
import {
  DAYS_SHORT_ID,
  calendarGrid,
  currentMonth,
  formatFullDay,
  formatShortDay,
  monthEndISO,
  monthLabel,
  monthStartISO,
  shiftMonth,
  todayISO,
  weekLabel,
} from '../lib/dates.js'
import { formatRupiah, formatAxisMoney } from '../lib/money.js'

async function listMonthTransactions(from, to, signal) {
  const items = []
  let offset = 0
  let total = Infinity
  while (items.length < total) {
    const page = await api.transactions.list({ from, to, limit: 200, offset }, signal)
    const rows = Array.isArray(page?.items) ? page.items : []
    if (!rows.length) break
    items.push(...rows)
    total = Number(page?.total) || items.length
    offset += rows.length
  }
  return { items, total: items.length }
}

export default function CalendarPage() {
  const { push } = useToast()
  const [month, setMonth] = useState(currentMonth())
  const [transactions, setTransactions] = useState([])
  const [notes, setNotes] = useState({})
  const [accounts, setAccounts] = useState([])
  const [categories, setCategories] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [selectedDate, setSelectedDate] = useState('')
  const [noteDraft, setNoteDraft] = useState('')
  const [noteSaving, setNoteSaving] = useState(false)
  const [quickDate, setQuickDate] = useState('')
  const [quickOpen, setQuickOpen] = useState(false)

  const load = useCallback(async (signal) => {
    setLoading(true)
    setError('')
    try {
      const from = monthStartISO(month)
      const to = monthEndISO(month)
      const [txResult, noteResult, accountList, categoryList] = await Promise.all([
        listMonthTransactions(from, to, signal),
        api.dayNotes.list(from, to, signal),
        api.accounts.list(signal),
        api.categories.list(undefined, signal),
      ])
      setTransactions(Array.isArray(txResult?.items) ? txResult.items : [])
      setNotes(Object.fromEntries((Array.isArray(noteResult) ? noteResult : []).map((note) => [note.date, note.note])))
      setAccounts(Array.isArray(accountList) ? accountList : [])
      setCategories(Array.isArray(categoryList) ? categoryList : [])
    } catch (err) {
      if (err?.name === 'AbortError') return
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [month])

  useEffect(() => {
    const controller = new AbortController()
    load(controller.signal)
    return () => controller.abort()
  }, [load])

  const grid = useMemo(() => calendarGrid(month), [month])

  const byDate = useMemo(() => {
    const map = new Map()
    for (const tx of transactions) {
      if (!map.has(tx.date)) map.set(tx.date, [])
      map.get(tx.date).push(tx)
    }
    return map
  }, [transactions])

  const dayStats = useMemo(() => {
    const map = new Map()
    for (const [date, rows] of byDate.entries()) {
      let expense = 0
      let income = 0
      for (const tx of rows) {
        if (tx.type === 'expense' || tx.type === 'bill') expense += Number(tx.amount) || 0
        if (tx.type === 'income') income += Number(tx.amount) || 0
      }
      map.set(date, { expense, income, count: rows.length })
    }
    return map
  }, [byDate])

  const weekly = useMemo(() => {
    const buckets = new Map()
    for (const tx of transactions) {
      if (tx.type !== 'expense' && tx.type !== 'bill') continue
      const day = Number(tx.date.slice(8, 10))
      const week = Math.min(5, Math.floor((day - 1) / 7) + 1)
      buckets.set(week, (buckets.get(week) || 0) + (Number(tx.amount) || 0))
    }
    return [1, 2, 3, 4, 5].map((week) => ({ week, label: weekLabel(week), expense: buckets.get(week) || 0 }))
  }, [transactions])

  const monthTotals = useMemo(() => {
    let expense = 0
    let income = 0
    for (const tx of transactions) {
      if (tx.type === 'expense' || tx.type === 'bill') expense += Number(tx.amount) || 0
      if (tx.type === 'income') income += Number(tx.amount) || 0
    }
    return { expense, income }
  }, [transactions])

  const selectedRows = selectedDate ? byDate.get(selectedDate) || [] : []
  const selectedStats = selectedDate ? dayStats.get(selectedDate) : null

  const openDay = (cell) => {
    if (!cell.inMonth) setMonth(cell.key.slice(0, 7))
    setSelectedDate(cell.key)
    setNoteDraft(notes[cell.key] || '')
  }

  const closeDay = () => {
    setSelectedDate('')
    setNoteDraft('')
  }

  const saveNote = async () => {
    if (!selectedDate) return
    setNoteSaving(true)
    try {
      const result = await api.dayNotes.put(selectedDate, noteDraft)
      setNotes((current) => ({ ...current, [selectedDate]: result?.note ?? noteDraft }))
      push('Catatan hari disimpan.')
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setNoteSaving(false)
    }
  }

  const openQuickAdd = (date) => {
    setQuickDate(date)
    setQuickOpen(true)
  }

  const weekMax = Math.max(1, ...weekly.map((item) => item.expense))
  const isCurrent = month === currentMonth()

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Ritme harian"
        title="Kalender"
        subtitle="Lihat pola belanja per hari, catatan, dan pekan dalam satu grid."
        actions={
          <div className="month-switcher glass">
            <button className="icon-button ghost" type="button" aria-label="Bulan sebelumnya" onClick={() => setMonth(shiftMonth(month, -1))}>
              <ChevronLeft size={18} />
            </button>
            <label className="month-input-label">
              <span className="sr-only">Pilih bulan</span>
              <input type="month" className="month-input" value={month} onChange={(event) => setMonth(event.target.value || currentMonth())} />
            </label>
            <button className="icon-button ghost" type="button" aria-label="Bulan berikutnya" onClick={() => setMonth(shiftMonth(month, 1))}>
              <ChevronRight size={18} />
            </button>
            {!isCurrent ? (
              <button className="btn ghost sm" type="button" onClick={() => setMonth(currentMonth())}>Hari ini</button>
            ) : null}
            <button className="icon-button ghost" type="button" aria-label="Muat ulang" onClick={() => load()} disabled={loading}>
              <RefreshCw size={16} className={loading ? 'spin' : ''} />
            </button>
          </div>
        }
      />

      {error ? <ErrorState message={error} onRetry={() => load()} /> : null}

      <div className="calendar-layout">
        <section className="glass card calendar-card" aria-label={`Kalender ${monthLabel(month)}`}>
          <div className="calendar-summary">
            <div>
              <span className="tiny muted">Pengeluaran</span>
              <strong className="expense-text">{formatRupiah(monthTotals.expense)}</strong>
            </div>
            <div>
              <span className="tiny muted">Pemasukan</span>
              <strong className="income-text">{formatRupiah(monthTotals.income)}</strong>
            </div>
            <div className="calendar-summary-hint">
              <CircleDot size={13} /> tanda catatan hari
            </div>
          </div>

          <div className="calendar-weekdays" aria-hidden="true">
            {DAYS_SHORT_ID.map((day) => <span key={day}>{day}</span>)}
          </div>

          {loading && !transactions.length ? (
            <div className="calendar-skeleton">
              {Array.from({ length: 35 }).map((_, index) => <Skeleton key={index} height={62} radius={12} />)}
            </div>
          ) : (
            <div className="calendar-grid" role="grid" aria-label="Hari dalam bulan">
              {grid.map((cell) => {
                const stats = dayStats.get(cell.key)
                const hasNote = Boolean(notes[cell.key]?.trim())
                const isToday = cell.key === todayISO()
                return (
                  <button
                    key={cell.key}
                    type="button"
                    role="gridcell"
                    className={`calendar-day${cell.inMonth ? '' : ' outside'}${isToday ? ' today' : ''}${hasNote ? ' has-note' : ''}${stats?.count ? ' has-tx' : ''}`}
                    onClick={() => openDay(cell)}
                    aria-label={`${formatFullDay(cell.key)}${stats?.expense ? `, pengeluaran ${formatRupiah(stats.expense)}` : ''}${hasNote ? ', ada catatan' : ''}`}
                    title={stats?.expense ? formatRupiah(stats.expense) : ''}
                  >
                    <span className="cal-day-num">{cell.day}</span>
                    {stats?.expense ? (
                      <span className="cal-day-amount">{formatAxisMoney(stats.expense)}</span>
                    ) : null}
                    <span className="cal-day-markers">
                      {hasNote ? <span className="cal-note-dot" title="Ada catatan" /> : null}
                      {stats?.income ? <span className="cal-income-dot" title="Ada pemasukan" /> : null}
                    </span>
                  </button>
                )
              })}
            </div>
          )}
        </section>

        <aside className="calendar-side">
          <section className="glass card">
            <div className="card-head">
              <div>
                <h2>Per pekan</h2>
                <p>Akumulasi pengeluaran</p>
              </div>
            </div>
            <div className="weekly-list">
              {weekly.map((item) => (
                <div className="weekly-item" key={item.week}>
                  <span className="weekly-label">{item.label}</span>
                  <div className="progress-track">
                    <span
                      className="progress-fill"
                      style={{ width: `${Math.round((item.expense / weekMax) * 100)}%`, '--progress-color': '#8eb5ff' }}
                    />
                  </div>
                  <span className="weekly-value">{formatRupiah(item.expense)}</span>
                </div>
              ))}
            </div>
          </section>

          <section className="glass card">
            <div className="card-head">
              <div>
                <h2>Catatan hari</h2>
                <p>Terbaru bulan ini</p>
              </div>
              <NotebookPen size={17} className="muted" />
            </div>
            {Object.entries(notes).filter(([, note]) => note?.trim()).sort(([a], [b]) => b.localeCompare(a)).slice(0, 6).length ? (
              <div className="note-list">
                {Object.entries(notes)
                  .filter(([, note]) => note?.trim())
                  .sort(([a], [b]) => b.localeCompare(a))
                  .slice(0, 6)
                  .map(([date, note]) => (
                    <button key={date} className="note-mini" type="button" onClick={() => openDay({ key: date, inMonth: true })}>
                      <span className="note-date">{formatShortDay(date)}</span>
                      <span className="note-text">{note}</span>
                    </button>
                  ))}
              </div>
            ) : (
              <EmptyState compact icon={NotebookPen} title="Belum ada catatan" message="Buka tanggal untuk menulis catatan singkat." />
            )}
          </section>

          <section className="glass card calendar-tip-card">
            <Plus size={17} />
            <div>
              <strong>Catat cepat</strong>
              <p>Buka tanggal mana pun, lalu simpan transaksi untuk hari itu tanpa mengubah urutan kerja.</p>
            </div>
          </section>
        </aside>
      </div>

      <Modal
        open={Boolean(selectedDate)}
        onClose={closeDay}
        title={selectedDate ? formatFullDay(selectedDate) : ''}
        description={selectedStats ? `${selectedRows.length} transaksi · keluar ${formatRupiah(selectedStats.expense)} · masuk ${formatRupiah(selectedStats.income)}` : ''}
        variant="sheet"
        size="md"
        footer={
          <>
            <button className="btn ghost" type="button" onClick={closeDay}>Tutup</button>
            <button className="btn primary" type="button" onClick={() => openQuickAdd(selectedDate)}>
              <Plus size={16} /> Catat tanggal ini
            </button>
          </>
        }
      >
        <div className="day-drawer">
          <section>
            <div className="section-mini-head">
              <h3>Transaksi</h3>
              <span className="tiny muted">{selectedRows.length} entri</span>
            </div>
            {selectedRows.length ? (
              <div className="tx-list day-tx-list">
                {[...selectedRows]
                  .sort((a, b) => Number(b.id) - Number(a.id))
                  .map((tx) => <TransactionRow key={tx.id} transaction={tx} compact />)}
              </div>
            ) : (
              <EmptyState compact icon={ReceiptText} title="Belum ada transaksi" message="Hari ini masih kosong." />
            )}
          </section>

          <section className="day-note-editor">
            <div className="section-mini-head">
              <h3>Catatan hari</h3>
              <span className="tiny muted">{noteDraft.trim() ? `${noteDraft.trim().length} karakter` : 'Opsional'}</span>
            </div>
            <label className="sr-only" htmlFor="day-note">Catatan untuk {selectedDate}</label>
            <textarea
              id="day-note"
              className="input note-textarea"
              rows={4}
              maxLength={1000}
              placeholder="mis. hemat hari ini, ada pengeluaran tak terduga…"
              value={noteDraft}
              onChange={(event) => setNoteDraft(event.target.value)}
            />
            <div className="day-note-actions">
              <span className="tiny muted">Tersimpan otomatis hanya saat tombol ditekan.</span>
              <button
                className="btn primary sm"
                type="button"
                onClick={saveNote}
                disabled={noteSaving || noteDraft === (notes[selectedDate] || '')}
              >
                {noteSaving ? 'Menyimpan…' : 'Simpan catatan'}
              </button>
            </div>
          </section>
        </div>
      </Modal>

      <TransactionSheet
        open={quickOpen}
        onClose={() => setQuickOpen(false)}
        accounts={accounts}
        categories={categories}
        defaultDate={quickDate}
        onSaved={() => {
          load()
          if (selectedDate) setNoteDraft((current) => current)
        }}
      />
    </div>
  )
}
