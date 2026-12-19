import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  ArrowDownLeft,
  ArrowUpRight,
  CalendarClock,
  ChevronLeft,
  ChevronRight,
  Landmark,
  PiggyBank,
  ReceiptText,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Target,
  WalletCards,
} from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import MonthPicker from '../components/MonthPicker.jsx'
import Money from '../components/Money.jsx'
import TransactionRow from '../components/TransactionRow.jsx'
import TransactionSheet from '../components/TransactionSheet.jsx'
import BillPayModal from '../components/BillPayModal.jsx'
import { CategoryDonut, DailyChart, WeeklyChart } from '../components/Charts.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { SkeletonCard, SkeletonRows } from '../components/Skeleton.jsx'
import { api, errorMessage } from '../lib/api.js'
import { currentMonth, monthEndISO, shiftMonth } from '../lib/dates.js'
import { formatRupiah, percentOf } from '../lib/money.js'
import { BILL_STATUS, accountMeta, categoryColor } from '../lib/visuals.jsx'

const SUMMARY_CARDS = [
  { key: 'net', label: 'Sisa bulan ini', icon: WalletCards, tone: 'accent', mode: 'signed' },
  { key: 'income', label: 'Pemasukan', icon: ArrowDownLeft, tone: 'positive', mode: 'signed' },
  { key: 'expense', label: 'Pengeluaran', icon: ArrowUpRight, tone: 'negative', mode: 'plain' },
  { key: 'bills', label: 'Tagihan bulan ini', icon: ReceiptText, tone: 'warning', mode: 'plain' },
  { key: 'saving', label: 'Ditabung', icon: PiggyBank, tone: 'accent', mode: 'plain' },
  { key: 'safe_to_spend', label: 'Aman dibelanjakan', icon: ShieldCheck, tone: 'positive', mode: 'plain' },
]

function statSub(key, summary, accountCount) {
  if (key === 'income') return `Pengeluaran ${formatRupiah(summary?.expense)} bulan ini`
  if (key === 'expense') return `${percentOf(Number(summary?.expense || 0), summary?.income)}% dari pemasukan`
  if (key === 'bills') return `${accountCount} akun terhubung`
  if (key === 'saving') return 'Transfer ke tabungan'
  if (key === 'safe_to_spend') return 'Setelah tagihan dan target tabungan'
  return ''
}

function StatRow({ card, summary, accountCount }) {
  const Icon = card.icon
  return (
    <div className={`stat-row tone-${card.tone}`}>
      <span className="stat-icon" aria-hidden="true">
        <Icon size={16} />
      </span>
      <div className="stat-copy">
        <span className="stat-label">{card.label}</span>
        <span className="stat-sub">{statSub(card.key, summary, accountCount)}</span>
      </div>
      <strong className="stat-value money">{formatRupiah(Number(summary?.[card.key] || 0))}</strong>
    </div>
  )
}

const WAVE_PATH = 'M0 20 Q75 2 150 20 T300 20 T450 20 T600 20 T750 20 T900 20 T1050 20 T1200 20 V40 H0Z'

function LiquidHero({ summary }) {
  const income = Number(summary?.income || 0)
  const net = Number(summary?.net || 0)
  const level = income > 0 ? Math.min(1, Math.max(0, net / income)) : 0
  const pct = Math.round(level * 100)
  let sub = 'Belum ada pemasukan bulan ini'
  if (income > 0) sub = net >= 0 ? `${pct}% pemasukan masih tersisa` : `Lewat ${formatRupiah(-net)} dari pemasukan`
  return (
    <article className={`dash-hero${net < 0 ? ' is-over' : ''}`} style={{ '--level': level }}>
      <div className="hero-liquid" aria-hidden="true">
        <svg className="hero-wave back" viewBox="0 0 1200 40" preserveAspectRatio="none"><path d={WAVE_PATH} /></svg>
        <svg className="hero-wave front" viewBox="0 0 1200 40" preserveAspectRatio="none"><path d={WAVE_PATH} /></svg>
        <span className="hero-body" />
      </div>
      <div className="hero-copy">
        <span className="hero-label">Sisa bulan ini</span>
        <strong className="hero-value money">{formatRupiah(net)}</strong>
        <span className="hero-sub">{sub}</span>
      </div>
      <span className="hero-formula">Pemasukan − pengeluaran − tagihan − tabungan</span>
    </article>
  )
}

export default function Dashboard() {
  const navigate = useNavigate()
  const [month, setMonth] = useState(currentMonth())
  const [accountId, setAccountId] = useState('')
  const [data, setData] = useState(null)
  const [categories, setCategories] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [editing, setEditing] = useState(null)
  const [payBill, setPayBill] = useState(null)

  const load = useCallback(async (signal) => {
    setLoading(true)
    setError('')
    try {
      const [dashboard, categoryList] = await Promise.all([
        api.dashboard.get(month, accountId || undefined, signal),
        api.categories.list(undefined, signal),
      ])
      setData(dashboard)
      setCategories(Array.isArray(categoryList) ? categoryList : [])
    } catch (err) {
      if (err?.name === 'AbortError') return
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [month, accountId])

  useEffect(() => {
    const controller = new AbortController()
    load(controller.signal)
    return () => controller.abort()
  }, [load])

  const accounts = useMemo(() => {
    const list = data?.accounts || []
    if (month === currentMonth()) return list.filter((account) => !account.archived)
    return list.filter((account) => (
      Number(account.month_income) > 0 ||
      Number(account.month_expense) > 0 ||
      Number(account.month_net) !== 0
    ))
  }, [data, month])
  const bills = useMemo(() => {
    const list = (data?.bills || []).filter((bill) => (
      month === currentMonth() || bill.status === 'paid'
    ))
    const order = { overdue: 0, due: 1, unpaid: 2, paid: 3 }
    return [...list].sort((a, b) => (order[a.status] ?? 9) - (order[b.status] ?? 9) || a.due_day - b.due_day)
  }, [data, month])
  const unpaidBills = bills.filter((bill) => bill.status !== 'paid')
  const summaries = data?.summary || {}
  const categoriesWithSpend = data?.categories || []
  const topBudgets = [...categoriesWithSpend]
    .filter((item) => Number(item.budget) > 0)
    .sort((a, b) => Number(b.pct) - Number(a.pct))
    .slice(0, 5)
  const isCurrent = month === currentMonth()
  const averageDivisor = isCurrent
    ? new Date().getDate()
    : Number(monthEndISO(month).slice(8, 10)) || 1

  const openTx = (tx) => {
    if (tx?.id) setEditing(tx)
  }

  const openCategory = (category) => {
    if (!category?.category_id) return
    navigate(`/transactions?category_id=${category.category_id}&month=${month}`)
  }

  const openWeek = (week) => {
    if (!week?.start_date || !week?.end_date) return
    navigate(`/transactions?from=${week.start_date}&to=${week.end_date}&month=${month}`)
  }

  return (
    <div className="page-stack">
      <PageHeader
        title={<MonthPicker variant="title" value={month} max={currentMonth()} onChange={setMonth} label="Bulan ringkasan" />}
        actions={
          <>
          {data ? (
            <label className="account-filter">
              <span className="sr-only">Filter akun</span>
              <select className="input compact-select" value={accountId} onChange={(event) => setAccountId(event.target.value)}>
                <option value="">Semua akun</option>
                {accounts.map((account) => (
                  <option key={account.id} value={account.id}>{account.name}</option>
                ))}
              </select>
            </label>
          ) : null}
          <div className="month-switcher">
            <button
              className="icon-button ghost"
              type="button"
              aria-label="Bulan sebelumnya"
              onClick={() => setMonth(shiftMonth(month, -1))}
            >
              <ChevronLeft size={18} />
            </button>
            <button
              className="icon-button ghost"
              type="button"
              aria-label="Bulan berikutnya"
              disabled={isCurrent}
              onClick={() => setMonth(shiftMonth(month, 1))}
            >
              <ChevronRight size={18} />
            </button>
            {!isCurrent ? (
              <button className="btn ghost sm" type="button" onClick={() => setMonth(currentMonth())}>
                Bulan ini
              </button>
            ) : null}
            <button
              className="icon-button ghost"
              type="button"
              aria-label="Muat ulang"
              onClick={() => load()}
              disabled={loading}
            >
              <RefreshCw size={16} className={loading ? 'spin' : ''} />
            </button>
          </div>
          </>
        }
      />

      {error ? <ErrorState message={error} onRetry={() => load()} /> : null}

      {data ? (
        <nav className="mobile-quick-nav" aria-label="Lompat ke bagian dashboard">
          {[
            ['dash-summary', 'Ringkasan'],
            ['dash-charts', 'Grafik'],
            ['dash-accounts', 'Akun'],
            ['dash-bills', 'Tagihan'],
            ['dash-recent', 'Terbaru'],
          ].map(([id, label]) => (
            <button key={id} type="button" onClick={() => document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })}>
              {label}
            </button>
          ))}
        </nav>
      ) : null}

      {loading && !data ? (
        <>
          <div className="summary-grid">
            {Array.from({ length: 6 }).map((_, index) => <SkeletonCard key={index} lines={2} />)}
          </div>
          <div className="dash-grid">
            <div className="glass card"><SkeletonRows rows={5} /></div>
            <div className="glass card"><SkeletonRows rows={5} /></div>
          </div>
        </>
      ) : null}

      {data ? (
        <>
          <section className="dash-top" id="dash-summary" aria-label="Ringkasan keuangan">
            <LiquidHero summary={summaries} />
            <div className="glass stat-list">
              {SUMMARY_CARDS.filter((card) => card.key !== 'net' && (isCurrent || card.key !== 'safe_to_spend')).map((card) => (
                <StatRow key={card.key} card={card} summary={summaries} accountCount={accounts.length} />
              ))}
            </div>
          </section>

          {data.insights?.length ? (
            <div className="insight-strip glass">
              <span className="insight-icon"><Sparkles size={17} /></span>
              <div className="insight-list">
                {data.insights.slice(0, 3).map((insight, index) => (
                  <span key={index}>{insight}</span>
                ))}
              </div>
            </div>
          ) : null}

          <div className="dash-grid charts-grid" id="dash-charts">
            <section className="glass card chart-card">
              <div className="card-head">
                <div>
                  <h2>Arus harian</h2>
                  <p>Pengeluaran per hari</p>
                </div>
                <div className="chart-legend-inline">
                  <span><i style={{ background: '#fb7185' }} /> Pengeluaran</span>
                </div>
              </div>
              <DailyChart data={data.daily || []} />
            </section>

            <section className="glass card chart-card">
              <div className="card-head">
                <div>
                  <h2>Komposisi kategori</h2>
                  <p>Ke mana uang pergi bulan ini</p>
                </div>
                <button className="link-button" type="button" onClick={() => navigate('/budgets')}>
                  Budget <ChevronRight size={14} />
                </button>
              </div>
              <CategoryDonut categories={categoriesWithSpend} onSelect={openCategory} />
            </section>
          </div>

          <div className="dash-grid three-col">
            <section className="glass card" id="dash-accounts">
              <div className="card-head">
                <div>
                  <h2>Akun</h2>
                  <p>{accounts.length} akun</p>
                </div>
                <button className="link-button" type="button" onClick={() => navigate('/accounts')}>
                  Kelola <ChevronRight size={14} />
                </button>
              </div>
              <div className="account-mini-list">
                {accounts.length ? accounts.map((account) => {
                  const meta = accountMeta(account)
                  const Icon = meta.icon
                  return (
                    <button key={account.id} className="account-mini" type="button" onClick={() => navigate('/accounts')}>
                      <span className="account-mini-icon" style={{ '--accent': account.color || '#93c5fd' }}>
                        <Icon size={17} />
                      </span>
                      <span className="account-mini-copy">
                        <strong>{account.name}</strong>
                        <span>Masuk {formatRupiah(account.month_income)} · Keluar {formatRupiah(account.month_expense)}</span>
                      </span>
                      <Money value={account.month_net} tone={Number(account.month_net) < 0 ? 'negative' : 'neutral'} />
                    </button>
                  )
                }) : (
                  <EmptyState compact icon={Landmark} title="Belum ada akun" message="Tambahkan akun untuk mulai mencatat." />
                )}
              </div>
            </section>

            <section className="glass card">
              <div className="card-head">
                <div>
                  <h2>Mingguan</h2>
                  <p>Total pengeluaran per pekan</p>
                </div>
                <CalendarClock size={17} className="muted" />
              </div>
              <WeeklyChart data={data.weekly || []} onSelect={openWeek} />
              <div className="mini-stat-row">
                <span>Rata-rata / hari <strong>{formatRupiah(Number(summaries.expense || 0) / Math.max(1, averageDivisor))}</strong></span>
                <span>Total budget <strong>{formatRupiah(summaries.budget_total)}</strong></span>
              </div>
            </section>

            <section className="glass card" id="dash-bills">
              <div className="card-head">
                <div>
                  <h2>Tagihan</h2>
                  <p>{unpaidBills.length} belum lunas</p>
                </div>
                <button className="link-button" type="button" onClick={() => navigate('/bills')}>
                  Semua <ChevronRight size={14} />
                </button>
              </div>
              {bills.length ? (
                <div className="bill-mini-list">
                  {bills.slice(0, 5).map((bill) => {
                    const status = BILL_STATUS[bill.status] || BILL_STATUS.unpaid
                    return (
                      <div className="bill-mini" key={bill.id}>
                        <span className={`status-dot status-${bill.status}`} aria-hidden="true" />
                        <span className="bill-mini-copy">
                          <strong>{bill.name}</strong>
                          <span>Jatuh tempo {bill.due_day} · <em className={`status-${bill.status}`}>{status.label}</em></span>
                        </span>
                        <span className="bill-mini-amount">
                          <Money value={bill.amount} />
                          {bill.status !== 'paid' ? (
                            <button className="btn ghost xs" type="button" onClick={() => setPayBill(bill)}>Bayar</button>
                          ) : null}
                        </span>
                      </div>
                    )
                  })}
                </div>
              ) : (
                <EmptyState compact icon={ReceiptText} title="Tidak ada tagihan" message="Tagihan rutin akan muncul di sini." />
              )}
            </section>
          </div>

          <div className="dash-grid two-col">
            <section className="glass card">
              <div className="card-head">
                <div>
                  <h2>Budget terpakai</h2>
                  <p>Kategori dengan progres tertinggi</p>
                </div>
                <button className="link-button" type="button" onClick={() => navigate('/budgets')}>
                  Atur <ChevronRight size={14} />
                </button>
              </div>
              {topBudgets.length ? (
                <div className="budget-mini-list">
                  {topBudgets.map((category) => (
                    <div className="budget-mini" key={category.category_id}>
                      <div className="budget-mini-head">
                        <span><i style={{ background: categoryColor(category) }} /> {category.name}</span>
                        <span>{formatRupiah(category.spent)} / {formatRupiah(category.budget)}</span>
                      </div>
                      <div className="progress-track">
                        <span
                          className={`progress-fill${percentOf(category.spent, category.budget) > 100 ? ' over' : ''}`}
                          style={{ width: `${Math.min(100, percentOf(category.spent, category.budget))}%`, '--progress-color': categoryColor(category) }}
                        />
                      </div>
                      <div className="budget-mini-foot">
                        <span>{percentOf(category.spent, category.budget)}% terpakai</span>
                        <span>Sisa {formatRupiah(category.remaining)}</span>
                      </div>
                    </div>
                  ))}
                </div>
              ) : (
                <EmptyState
                  compact
                  icon={Target}
                  title="Belum ada budget"
                  message="Tetapkan batas per kategori agar sisa uang lebih jelas."
                  action={<button className="btn ghost sm" type="button" onClick={() => navigate('/budgets')}>Buat budget</button>}
                />
              )}
            </section>

            <section className="glass card" id="dash-recent">
              <div className="card-head">
                <div>
                  <h2>Transaksi terbaru</h2>
                  <p>Ketuk untuk mengubah</p>
                </div>
                <button className="link-button" type="button" onClick={() => navigate('/transactions')}>
                  Semua <ChevronRight size={14} />
                </button>
              </div>
              {data.recent?.length ? (
                <div className="tx-list compact-list">
                  {data.recent.slice(0, 7).map((tx) => (
                    <TransactionRow
                      key={tx.id}
                      transaction={tx}
                      compact
                      showDate
                      onSelect={openTx}
                    />
                  ))}
                </div>
              ) : (
                <EmptyState
                  compact
                  icon={ReceiptText}
                  title="Belum ada transaksi"
                  message="Mulai dari catatan pertama bulan ini."
                  action={<button className="btn ghost sm" type="button" onClick={() => navigate('/transactions?add=1')}>Catat transaksi</button>}
                />
              )}
            </section>
          </div>
        </>
      ) : null}

      <TransactionSheet
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
        initial={editing}
        accounts={accounts}
        categories={categories}
        defaultAccountId={accountId}
        onSaved={() => load()}
      />
      <BillPayModal
        open={Boolean(payBill)}
        onClose={() => setPayBill(null)}
        bill={payBill}
        month={month}
        accounts={accounts}
        onPaid={() => load()}
      />
    </div>
  )
}
