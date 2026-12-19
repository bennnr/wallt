import { useCallback, useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import {
  ChevronDown,
  ChevronUp,
  Download,
  Filter,
  Plus,
  ReceiptText,
  RefreshCw,
  Search,
  SlidersHorizontal,
  Trash2,
  X,
} from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import MonthPicker from '../components/MonthPicker.jsx'
import TransactionRow from '../components/TransactionRow.jsx'
import TransactionSheet from '../components/TransactionSheet.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { SkeletonRows } from '../components/Skeleton.jsx'
import { useMediaQuery } from '../lib/useMediaQuery.js'
import { useConfirm } from '../context/ConfirmContext.jsx'
import { useToast } from '../context/ToastContext.jsx'
import { api, errorMessage } from '../lib/api.js'
import { currentMonth, formatFullDay, monthEndISO, monthLabel, monthStartISO, shiftMonth } from '../lib/dates.js'
import { formatRupiah } from '../lib/money.js'

const TYPE_OPTIONS = [
  ['', 'Semua jenis'],
  ['expense', 'Pengeluaran'],
  ['income', 'Pemasukan'],
  ['transfer', 'Transfer'],
  ['saving', 'Tabungan'],
  ['bill', 'Tagihan'],
]

function csvEscape(value) {
  let text = String(value ?? '')
  if (/^[=+\-@\t\r]/.test(text)) text = `'${text}`
  return /[",\n\r]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text
}

function toCSV(items) {
  const header = ['Tanggal', 'Jenis', 'Nominal', 'Akun', 'Akun tujuan', 'Kategori', 'Catatan', 'Merchant']
  const lines = [header.join(',')]
  for (const tx of items) {
    lines.push([
      tx.date,
      tx.type,
      tx.amount,
      tx.account?.name || '',
      tx.to_account?.name || '',
      tx.category?.name || '',
      tx.note || '',
      tx.merchant || '',
    ].map(csvEscape).join(','))
  }
  return `\ufeff${lines.join('\r\n')}`
}

const MOBILE_QUERY = '(max-width: 640px)'
const DAY_PREVIEW_ROWS = 3

export default function Transactions() {
  const { push } = useToast()
  const confirm = useConfirm()
  const [searchParams, setSearchParams] = useSearchParams()
  const [accounts, setAccounts] = useState([])
  const [categories, setCategories] = useState([])
  const [month, setMonth] = useState(() => {
    const from = searchParams.get('from')
    return searchParams.get('month') || (from ? from.slice(0, 7) : currentMonth())
  })
  const [type, setType] = useState('')
  const [categoryId, setCategoryId] = useState(() => searchParams.get('category_id') || '')
  const [accountId, setAccountId] = useState('')
  const [rangeFrom, setRangeFrom] = useState(() => searchParams.get('from') || '')
  const [rangeTo, setRangeTo] = useState(() => searchParams.get('to') || '')
  const [q, setQ] = useState('')
  const [debouncedQ, setDebouncedQ] = useState('')
  const [items, setItems] = useState([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [loadingMore, setLoadingMore] = useState(false)
  const [error, setError] = useState('')
  const [filtersOpen, setFiltersOpen] = useState(false)
  const [sheetOpen, setSheetOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [selected, setSelected] = useState(() => new Set())
  const [exporting, setExporting] = useState(false)
  const isMobile = useMediaQuery(MOBILE_QUERY)
  const [expandedDays, setExpandedDays] = useState(() => new Set())

  const toggleDay = useCallback((date) => {
    setExpandedDays((current) => {
      const next = new Set(current)
      if (next.has(date)) next.delete(date)
      else next.add(date)
      return next
    })
  }, [])

  useEffect(() => {
    const timer = window.setTimeout(() => setDebouncedQ(q.trim()), 280)
    return () => window.clearTimeout(timer)
  }, [q])

  useEffect(() => {
    const controller = new AbortController()
    Promise.all([api.accounts.list(controller.signal), api.categories.list(undefined, controller.signal)])
      .then(([accountList, categoryList]) => {
        setAccounts(Array.isArray(accountList) ? accountList : [])
        setCategories(Array.isArray(categoryList) ? categoryList : [])
      })
      .catch((err) => {
        if (err?.name !== 'AbortError') setError(errorMessage(err))
      })
    return () => controller.abort()
  }, [])

  const load = useCallback(async (offset = 0, signal) => {
    if (offset > 0) setLoadingMore(true)
    else setLoading(true)
    setError('')
    try {
      const params = {
        from: rangeFrom || monthStartISO(month),
        to: rangeTo || monthEndISO(month),
        type: type || undefined,
        category_id: categoryId || undefined,
        account_id: accountId || undefined,
        q: debouncedQ || undefined,
        limit: 200,
        offset,
      }
      const result = await api.transactions.list(params, signal)
      const page = Array.isArray(result?.items) ? result.items : []
      setItems((current) => (offset > 0 ? [...current, ...page] : page))
      setTotal(Number(result?.total ?? page.length))
      if (offset === 0) setSelected(new Set())
    } catch (err) {
      if (err?.name === 'AbortError') return
      setError(errorMessage(err))
    } finally {
      setLoading(false)
      setLoadingMore(false)
    }
  }, [month, type, categoryId, accountId, debouncedQ, rangeFrom, rangeTo])

  useEffect(() => {
    const controller = new AbortController()
    load(0, controller.signal)
    return () => controller.abort()
  }, [load])

  useEffect(() => {
    const nextFrom = searchParams.get('from') || ''
    const nextTo = searchParams.get('to') || ''
    const nextMonth = searchParams.get('month') || ''
    const nextCategory = searchParams.get('category_id') || ''
    if (!nextFrom && !nextTo && !nextMonth && !nextCategory) return
    setRangeFrom(nextFrom)
    setRangeTo(nextTo)
    if (nextMonth) setMonth(nextMonth)
    else if (nextFrom) setMonth(nextFrom.slice(0, 7))
    setCategoryId(nextCategory)
  }, [searchParams])

  useEffect(() => {
    if (searchParams.get('add') !== '1') return
    setSheetOpen(true)
    const next = new URLSearchParams(searchParams)
    next.delete('add')
    setSearchParams(next, { replace: true })
  }, [searchParams, setSearchParams])

  const groups = useMemo(() => {
    const map = new Map()
    for (const tx of items) {
      if (!map.has(tx.date)) map.set(tx.date, [])
      map.get(tx.date).push(tx)
    }
    return [...map.entries()].sort(([a], [b]) => String(b).localeCompare(String(a)))
  }, [items])

  const totals = useMemo(() => {
    let income = 0
    let expense = 0
    for (const tx of items) {
      if (tx.type === 'income') income += Number(tx.amount) || 0
      if (tx.type === 'expense' || tx.type === 'bill') expense += Number(tx.amount) || 0
    }
    return { income, expense }
  }, [items])

  const activeFilterCount = [type, categoryId, accountId].filter(Boolean).length + (debouncedQ ? 1 : 0) + (rangeFrom ? 1 : 0)
  const changeMonth = (nextMonth) => {
    setMonth(nextMonth)
    setRangeFrom('')
    setRangeTo('')
    const next = new URLSearchParams(searchParams)
    next.delete('from')
    next.delete('to')
    next.delete('month')
    setSearchParams(next, { replace: true })
  }

  const clearRange = () => {
    setRangeFrom('')
    setRangeTo('')
    const next = new URLSearchParams(searchParams)
    next.delete('from')
    next.delete('to')
    setSearchParams(next, { replace: true })
  }
  const selectedCount = selected.size
  const allSelected = items.length > 0 && items.every((tx) => selected.has(tx.id))

  const clearFilters = () => {
    setType('')
    setCategoryId('')
    setAccountId('')
    setQ('')
    setRangeFrom('')
    setRangeTo('')
    const next = new URLSearchParams(searchParams)
    next.delete('from')
    next.delete('to')
    next.delete('category_id')
    setSearchParams(next, { replace: true })
  }

  const toggleSelected = (tx, checked) => {
    setSelected((current) => {
      const next = new Set(current)
      if (checked) next.add(tx.id)
      else next.delete(tx.id)
      return next
    })
  }

  const toggleAll = () => {
    setSelected(allSelected ? new Set() : new Set(items.map((tx) => tx.id)))
  }

  const removeOne = async (tx) => {
    const ok = await confirm({
      title: 'Hapus transaksi?',
      message: `${tx.note || tx.category?.name || 'Transaksi'} · ${formatRupiah(tx.amount)} pada ${tx.date}. Tindakan ini tidak bisa dibatalkan.`,
      confirmLabel: 'Hapus',
      danger: true,
    })
    if (!ok) return
    try {
      await api.transactions.remove(tx.id)
      push('Transaksi dihapus.')
      load(0)
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const removeSelected = async () => {
    const ok = await confirm({
      title: `Hapus ${selectedCount} transaksi?`,
      message: 'Semua transaksi terpilih akan dihapus permanen. Tindakan ini tidak bisa dibatalkan.',
      confirmLabel: 'Hapus semua',
      danger: true,
    })
    if (!ok) return
    try {
      await api.transactions.bulkRemove([...selected])
      push(`${selectedCount} transaksi dihapus.`)
      setSelected(new Set())
      load(0)
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const exportCSV = async () => {
    setExporting(true)
    try {
      const baseQuery = {
        from: rangeFrom || monthStartISO(month),
        to: rangeTo || monthEndISO(month),
        type: type || undefined,
        category_id: categoryId || undefined,
        account_id: accountId || undefined,
        q: debouncedQ || undefined,
        limit: 200,
      }
      const rows = []
      let total = Infinity
      let offset = 0
      while (offset < 10000 && offset < total) {
        const result = await api.transactions.list({ ...baseQuery, offset })
        const page = Array.isArray(result?.items) ? result.items : []
        rows.push(...page)
        total = Number(result?.total ?? rows.length)
        if (!page.length) break
        offset += page.length
      }
      if (!rows.length) {
        push('Tidak ada transaksi untuk diekspor.', 'info')
        return
      }
      const blob = new Blob([toCSV(rows)], { type: 'text/csv;charset=utf-8' })
      const url = URL.createObjectURL(blob)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = `wallt-transaksi-${month}.csv`
      document.body.appendChild(anchor)
      anchor.click()
      anchor.remove()
      setTimeout(() => URL.revokeObjectURL(url), 2000)
      push(`${rows.length} transaksi diekspor ke CSV.`)
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setExporting(false)
    }
  }

  const openEdit = (tx) => setEditing(tx)

  return (
    <div className="page-stack">
      <PageHeader
        title="Transaksi"
        subtitle="Cari, saring, dan rapikan catatan tanpa kehilangan konteks."
        actions={
          <>
            <button className="btn ghost" type="button" onClick={exportCSV} disabled={exporting || !items.length}>
              <Download size={16} /> <span className="desktop-inline">{exporting ? 'Mengekspor…' : 'CSV'}</span>
            </button>
            <button className="btn primary desktop-only" type="button" onClick={() => setSheetOpen(true)}>
              <Plus size={16} /> Catat
            </button>
          </>
        }
      />

      <section className="glass toolbar">
        <div className="toolbar-row">
          <div className="search-field">
            <Search size={16} aria-hidden="true" />
            <label className="sr-only" htmlFor="tx-search">Cari transaksi</label>
            <input
              id="tx-search"
              className="search-input"
              placeholder="Cari catatan, merchant, kategori…"
              value={q}
              onChange={(event) => setQ(event.target.value)}
            />
            {q ? (
              <button className="icon-button ghost" type="button" onClick={() => setQ('')} aria-label="Hapus pencarian">
                <X size={15} />
              </button>
            ) : null}
          </div>
          <button
            className={`btn ghost filter-toggle${filtersOpen ? ' active' : ''}`}
            type="button"
            onClick={() => setFiltersOpen((value) => !value)}
            aria-expanded={filtersOpen}
          >
            <SlidersHorizontal size={16} /> Filter
            {activeFilterCount ? <span className="filter-count">{activeFilterCount}</span> : null}
          </button>
          <MonthPicker variant="boxed" className="month-select-inline" label="Bulan" value={month} onChange={changeMonth} />
        </div>

        <div className={`filter-panel${filtersOpen ? ' open' : ''}`}>
          <label className="field compact">
            <span className="field-label">Jenis</span>
            <select className="input" value={type} onChange={(event) => setType(event.target.value)}>
              {TYPE_OPTIONS.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select>
          </label>
          <label className="field compact">
            <span className="field-label">Kategori</span>
            <select className="input" value={categoryId} onChange={(event) => setCategoryId(event.target.value)}>
              <option value="">Semua kategori</option>
              {categories.map((category) => (
                <option key={category.id} value={category.id}>{category.name}</option>
              ))}
            </select>
          </label>
          <label className="field compact">
            <span className="field-label">Akun</span>
            <select className="input" value={accountId} onChange={(event) => setAccountId(event.target.value)}>
              <option value="">Semua akun</option>
              {accounts.map((account) => (
                <option key={account.id} value={account.id}>{account.name}</option>
              ))}
            </select>
          </label>
          <div className="filter-actions">
            <button className="btn ghost sm" type="button" onClick={clearFilters} disabled={!activeFilterCount}>
              Bersihkan
            </button>
            <button className="btn ghost sm" type="button" onClick={() => load(0)} disabled={loading}>
              <RefreshCw size={14} className={loading ? 'spin' : ''} /> Muat
            </button>
          </div>
        </div>
      </section>

      {rangeFrom ? (
        <div className="active-filter-strip range-filter-strip glass">
          <span>Periode {formatFullDay(rangeFrom)}{rangeTo && rangeTo !== rangeFrom ? ` – ${formatFullDay(rangeTo)}` : ''}</span>
          <button className="icon-button ghost" type="button" aria-label="Hapus filter periode" onClick={clearRange}>
            <X size={14} />
          </button>
        </div>
      ) : null}

      <div className="list-summary">
        <div className="list-summary-totals">
          <span><strong>{total}</strong> transaksi</span>
          <span className="income-text">Masuk {formatRupiah(totals.income)}</span>
          <span className="expense-text">Keluar {formatRupiah(totals.expense)}</span>
        </div>
        <div className="list-summary-actions">
          {activeFilterCount ? (
            <button className="link-button" type="button" onClick={clearFilters}>
              <X size={13} /> Hapus filter
            </button>
          ) : null}
          <button className="link-button" type="button" onClick={() => changeMonth(shiftMonth(month, -1))}>
            {monthLabel(shiftMonth(month, -1), { long: false })}
          </button>
          <button className="link-button" type="button" onClick={() => changeMonth(shiftMonth(month, 1))}>
            {monthLabel(shiftMonth(month, 1), { long: false })}
          </button>
        </div>
      </div>

      {selectedCount ? (
        <div className="bulk-bar glass" role="region" aria-label="Aksi massal">
          <label className="checkbox-wrap">
            <input type="checkbox" checked={allSelected} onChange={toggleAll} aria-label="Pilih semua transaksi" />
            <span className="checkbox-mark" aria-hidden="true" />
          </label>
          <span><strong>{selectedCount}</strong> dipilih</span>
          <span className="bulk-total">
            {formatRupiah(items.filter((tx) => selected.has(tx.id)).reduce((sum, tx) => sum + (Number(tx.amount) || 0), 0))}
          </span>
          <div className="bulk-actions">
            <button className="btn ghost sm" type="button" onClick={() => setSelected(new Set())}>Batal</button>
            <button className="btn danger sm" type="button" onClick={removeSelected}>
              <Trash2 size={14} /> Hapus
            </button>
          </div>
        </div>
      ) : null}

      {error ? <ErrorState message={error} onRetry={() => load(0)} /> : null}

      {loading && !items.length ? (
        <div className="glass card"><SkeletonRows rows={8} /></div>
      ) : null}

      {!loading && !items.length && !error ? (
        <div className="glass card">
          <EmptyState
            icon={ReceiptText}
            title={activeFilterCount ? 'Tidak ada transaksi yang cocok' : 'Belum ada transaksi bulan ini'}
            message={activeFilterCount ? 'Coba longgarkan filter atau cari kata lain.' : 'Catat pengeluaran pertama lewat keypad cepat.'}
            action={
              activeFilterCount ? (
                <button className="btn ghost sm" type="button" onClick={clearFilters}>Bersihkan filter</button>
              ) : (
                <button className="btn primary sm" type="button" onClick={() => setSheetOpen(true)}>
                  <Plus size={15} /> Catat transaksi
                </button>
              )
            }
          />
        </div>
      ) : null}

      {groups.length ? (
        <div className="tx-groups">
          {groups.map(([date, rows]) => {
            const dayExpense = rows.reduce(
              (sum, tx) => sum + (tx.type === 'expense' || tx.type === 'bill' ? Number(tx.amount) : 0),
              0,
            )
            const collapsible = isMobile && rows.length > DAY_PREVIEW_ROWS
            const expanded = !collapsible || expandedDays.has(date)
            const visibleRows = expanded ? rows : rows.slice(0, DAY_PREVIEW_ROWS)
            const hiddenCount = rows.length - visibleRows.length
            return (
              <section className={`day-group${isMobile ? ' mobile-day-group' : ''}`} key={date}>
                <header className="day-group-head">
                  <div>
                    <span className="day-date">{formatFullDay(date)}</span>
                    <span className="day-count">{rows.length} transaksi</span>
                  </div>
                  <div className="day-head-right">
                    <span className="day-total">Keluar {formatRupiah(dayExpense)}</span>
                    {collapsible ? (
                      <button className="icon-button ghost day-toggle" type="button" aria-label={expanded ? 'Ringkas hari' : 'Buka hari'} aria-expanded={expanded} onClick={() => toggleDay(date)}>
                        {expanded ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
                      </button>
                    ) : null}
                  </div>
                </header>
                <div className="glass card tx-list">
                  {visibleRows.map((tx) => (
                    <TransactionRow
                      key={tx.id}
                      transaction={tx}
                      selectable
                      selected={selected.has(tx.id)}
                      onToggle={toggleSelected}
                      onSelect={openEdit}
                      onDelete={removeOne}
                    />
                  ))}
                  {collapsible ? (
                    <button className="day-show-more" type="button" aria-expanded={expanded} onClick={() => toggleDay(date)}>
                      {expanded
                        ? <>Tampilkan lebih sedikit <ChevronUp size={15} /></>
                        : <>Tampilkan {hiddenCount} transaksi lain <ChevronDown size={15} /></>}
                    </button>
                  ) : null}
                </div>
              </section>
            )
          })}
        </div>
      ) : null}

      {items.length < total ? (
        <div className="load-more">
          <button className="btn ghost" type="button" disabled={loadingMore} onClick={() => load(items.length)}>
            {loadingMore ? 'Memuat…' : `Muat ${Math.min(200, total - items.length)} lagi`}
            <ChevronDown size={16} />
          </button>
          <span className="tiny muted">{items.length} dari {total}</span>
        </div>
      ) : null}

      <p className="keyboard-hint">
        <Filter size={13} /> Tip: gunakan filter jenis dan akun untuk rekonsiliasi cepat. Pilih beberapa baris untuk hapus massal.
      </p>

      <TransactionSheet
        open={sheetOpen}
        onClose={() => setSheetOpen(false)}
        accounts={accounts}
        categories={categories}
        defaultDate={month === currentMonth() ? undefined : `${month}-01`}
        defaultAccountId={accountId}
        onSaved={() => load(0)}
      />
      <TransactionSheet
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
        initial={editing}
        accounts={accounts}
        categories={categories}
        onSaved={() => load(0)}
      />
    </div>
  )
}
