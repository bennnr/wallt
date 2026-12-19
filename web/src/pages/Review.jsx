import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  ComposedChart,
  Legend,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { ArrowDownRight, ArrowUpRight, BarChart3, CalendarRange, ChevronLeft, ChevronRight, CircleDollarSign, PiggyBank, Sparkles, TriangleAlert } from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { SkeletonRows } from '../components/Skeleton.jsx'
import { api, errorMessage } from '../lib/api.js'
import { monthLabel } from '../lib/dates.js'
import { formatRupiah } from '../lib/money.js'

const GROUP_ORDER = ['Living', 'Lifestyle', 'Family', 'Bills', 'Other', 'Savings']
const GROUP_COLORS = {
  Living: '#5eead4',
  Lifestyle: '#a7f3d0',
  Family: '#f9a8d4',
  Bills: '#fca5a5',
  Other: '#c4b5fd',
  Savings: '#fde047',
}

const compact = new Intl.NumberFormat('id-ID', { notation: 'compact', maximumFractionDigits: 1 })

function shortLabel(month) {
  return monthLabel(month, { long: false })
}

function moneyTick(value) {
  return compact.format(Number(value) || 0)
}

function ReviewTooltip({ active, payload, label }) {
  if (!active || !payload?.length) return null
  return (
    <div className="chart-tooltip glass">
      <strong>{label}</strong>
      {payload.map((item) => (
        <span key={item.dataKey} style={{ color: item.color || 'var(--text)' }}>
          {item.name}: {formatRupiah(item.value)}
        </span>
      ))}
    </div>
  )
}

function StatCard({ icon: Icon, label, value, sub, tone = 'neutral' }) {
  return (
    <div className={`glass review-stat review-stat-${tone}`}>
      <span className="review-stat-icon"><Icon size={17} /></span>
      <span className="tiny muted">{label}</span>
      <strong>{value}</strong>
      {sub ? <span className="tiny muted">{sub}</span> : null}
    </div>
  )
}

export default function Review() {
  const navigate = useNavigate()
  const currentYear = new Date().getFullYear()
  const [year, setYear] = useState(String(currentYear))
  const [data, setData] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    api.review.get(year, controller.signal)
      .then((result) => setData(result))
      .catch((err) => {
        if (err?.name !== 'AbortError') setError(errorMessage(err))
      })
      .finally(() => setLoading(false))
    return () => controller.abort()
  }, [year])

  const months = data?.months || []
  const totals = data?.totals || {}
  const insights = data?.insights || []
  const categories = data?.categories || []

  const cashflow = useMemo(() => months.map((month) => ({
    ...month,
    label: shortLabel(month.month),
    outflow: Number(month.outflow) || 0,
  })), [months])

  const allocation = useMemo(() => months.map((month) => ({
    label: shortLabel(month.month),
    ...Object.fromEntries(GROUP_ORDER.map((group) => [group, Number(month.groups?.[group]) || 0])),
    Savings: Number(month.saving) || 0,
  })), [months])

  const savings = useMemo(() => months.map((month) => ({
    label: shortLabel(month.month),
    rate: Number(month.savings_rate) || 0,
    net: Number(month.net) || 0,
  })), [months])

  const heatmapCategories = useMemo(() => categories.slice(0, 8), [categories])
  const maxCategoryMonth = useMemo(() => {
    let max = 0
    for (const category of heatmapCategories) {
      for (const month of months) max = Math.max(max, Number(category.months?.[month.month]) || 0)
    }
    return max
  }, [heatmapCategories, months])

  const yearOptions = useMemo(() => {
    const values = new Set([String(currentYear), year])
    for (const month of months) if (month.month) values.add(month.month.slice(0, 4))
    return [...values].sort((a, b) => Number(b) - Number(a))
  }, [months, currentYear, year])

  return (
    <div className="page-stack review-page">
      <PageHeader
        eyebrow="High-level review"
        title="Resume"
        subtitle="Bandingkan arus kas, alokasi kategori, dan kesehatan tiap bulan dalam satu pandangan."
        actions={
          <div className="review-year-switcher glass">
            <button className="icon-button ghost" type="button" aria-label="Tahun sebelumnya" onClick={() => setYear(String(Number(year) - 1))}>
              <ChevronLeft size={17} />
            </button>
            <select className="input compact-select" value={year} onChange={(event) => setYear(event.target.value)} aria-label="Pilih tahun">
              {yearOptions.map((option) => <option key={option} value={option}>{option}</option>)}
            </select>
            <button className="icon-button ghost" type="button" aria-label="Tahun berikutnya" onClick={() => setYear(String(Number(year) + 1))} disabled={Number(year) >= currentYear}>
              <ChevronRight size={17} />
            </button>
          </div>
        }
      />

      {error ? <ErrorState message={error} onRetry={() => setYear(year)} /> : null}

      {loading && !months.length ? (
        <div className="glass card"><SkeletonRows rows={8} /></div>
      ) : null}

      {!loading && !months.length && !error ? (
        <div className="glass card">
          <EmptyState
            icon={BarChart3}
            title={`Belum ada data ${year}`}
            message="Pilih tahun lain atau tambahkan transaksi terlebih dahulu."
          />
        </div>
      ) : null}

      {months.length ? (
        <>
          <section className="review-stat-grid">
            <StatCard icon={ArrowDownRight} label="Total pemasukan" value={formatRupiah(totals.income)} sub={`${months.length} bulan`} tone="positive" />
            <StatCard icon={ArrowUpRight} label="Total pengeluaran" value={formatRupiah(totals.outflow)} sub={`Rata-rata ${formatRupiah(totals.average_outflow)}/bulan`} tone="negative" />
            <StatCard icon={CircleDollarSign} label="Net periode" value={formatRupiah(totals.net)} sub={`Rata-rata ${formatRupiah(totals.average_net)}/bulan`} tone={Number(totals.net) >= 0 ? 'positive' : 'negative'} />
            <StatCard icon={PiggyBank} label="Savings rate" value={`${Number(totals.savings_rate || 0).toFixed(1)}%`} sub={`Surplus ${totals.surplus_months || 0} · defisit ${totals.deficit_months || 0}`} tone="accent" />
            <StatCard icon={Sparkles} label="Bulan terbaik" value={totals.best_month ? shortLabel(totals.best_month) : '—'} sub={totals.best_month ? formatRupiah(totals.best_net) : ''} tone="positive" />
            <StatCard icon={TriangleAlert} label="Bulan terendah" value={totals.worst_month ? shortLabel(totals.worst_month) : '—'} sub={totals.worst_month ? formatRupiah(totals.worst_net) : ''} tone="warning" />
          </section>

          <div className="review-chart-grid">
            <section className="glass card review-chart-card review-chart-wide">
              <div className="card-head">
                <div>
                  <h2>Arus kas bulanan</h2>
                  <p>Income, total outflow, dan net per bulan</p>
                </div>
                <span className="chart-legend-inline">
                  <span><i style={{ background: '#6ee7b7' }} /> Masuk</span>
                  <span><i style={{ background: '#fb7185' }} /> Keluar</span>
                  <span><i style={{ background: '#c4b5fd' }} /> Net</span>
                </span>
              </div>
              <div className="chart-frame review-chart">
                <ResponsiveContainer width="100%" height="100%">
                  <ComposedChart data={cashflow} margin={{ top: 10, right: 12, left: -16, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke="var(--chart-grid)" vertical={false} />
                    <XAxis dataKey="label" tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={false} tickLine={false} />
                    <YAxis tickFormatter={moneyTick} tick={{ fill: 'var(--muted)', fontSize: 10 }} axisLine={false} tickLine={false} width={54} />
                    <Tooltip content={<ReviewTooltip />} />
                    <Bar dataKey="income" name="Masuk" fill="#6ee7b7" radius={[5, 5, 0, 0]} maxBarSize={26} />
                    <Bar dataKey="outflow" name="Keluar" fill="#fb7185" radius={[5, 5, 0, 0]} maxBarSize={26} />
                    <Line type="monotone" dataKey="net" name="Net" stroke="#c4b5fd" strokeWidth={2.5} dot={{ r: 3, fill: '#c4b5fd' }} />
                  </ComposedChart>
                </ResponsiveContainer>
              </div>
            </section>

            <section className="glass card review-chart-card">
              <div className="card-head">
                <div>
                  <h2>Alokasi kategori</h2>
                  <p>Komposisi outflow per kelompok</p>
                </div>
              </div>
              <div className="chart-frame review-chart">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={allocation} margin={{ top: 10, right: 8, left: -18, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke="var(--chart-grid)" vertical={false} />
                    <XAxis dataKey="label" tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={false} tickLine={false} />
                    <YAxis tickFormatter={moneyTick} tick={{ fill: 'var(--muted)', fontSize: 10 }} axisLine={false} tickLine={false} width={54} />
                    <Tooltip content={<ReviewTooltip />} />
                    <Legend wrapperStyle={{ fontSize: 11 }} />
                    {GROUP_ORDER.map((group) => (
                      <Bar key={group} dataKey={group} name={group} stackId="allocation" fill={GROUP_COLORS[group]} radius={group === 'Savings' ? [5, 5, 0, 0] : undefined} maxBarSize={30} />
                    ))}
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </section>

            <section className="glass card review-chart-card">
              <div className="card-head">
                <div>
                  <h2>Savings rate</h2>
                  <p>Persentase tabungan terhadap pemasukan</p>
                </div>
              </div>
              <div className="chart-frame review-chart review-chart-small">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={savings} margin={{ top: 8, right: 10, left: -20, bottom: 0 }}>
                    <defs>
                      <linearGradient id="reviewSavings" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="0%" stopColor="#fde047" stopOpacity={0.45} />
                        <stop offset="100%" stopColor="#fde047" stopOpacity={0.02} />
                      </linearGradient>
                    </defs>
                    <CartesianGrid strokeDasharray="3 3" stroke="var(--chart-grid)" vertical={false} />
                    <XAxis dataKey="label" tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={false} tickLine={false} />
                    <YAxis tickFormatter={(value) => `${Math.round(value)}%`} tick={{ fill: 'var(--muted)', fontSize: 10 }} axisLine={false} tickLine={false} width={40} />
                    <Tooltip formatter={(value) => `${Number(value).toFixed(1)}%`} labelFormatter={(label) => label} contentStyle={{ background: 'var(--glass-strong)', border: '1px solid var(--line)', borderRadius: 12 }} />
                    <Area type="monotone" dataKey="rate" name="Savings rate" stroke="#fde047" strokeWidth={2.5} fill="url(#reviewSavings)" />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </section>
          </div>

          <section className="glass card review-insights">
            <div className="card-head">
              <div><h2>Insight</h2><p>Yang perlu diperhatikan dari pola bulanan</p></div>
              <Sparkles size={18} className="accent-text" />
            </div>
            <ul className="review-insight-list">
              {insights.map((insight) => <li key={insight}>{insight}</li>)}
            </ul>
          </section>

          <section className="glass card review-heatmap-card">
            <div className="card-head">
              <div><h2>Heatmap kategori</h2><p>Kategori terbesar dibandingkan antar bulan</p></div>
              <span className="tiny muted">Klik sel untuk membuka transaksi</span>
            </div>
            <div className="review-heatmap-scroll">
              <div className="review-heatmap" style={{ '--heatmap-cols': months.length }}>
                <div className="review-heatmap-corner">Kategori</div>
                {months.map((month) => <div className="review-heatmap-month" key={month.month}>{shortLabel(month.month)}</div>)}
                {heatmapCategories.map((category) => (
                  <div className="review-heatmap-row" key={category.category_id || category.name}>
                    <div className="review-heatmap-name">
                      <span className="legend-dot" style={{ background: category.color || GROUP_COLORS[category.group] || '#94a3b8' }} />
                      {category.name}
                    </div>
                    {months.map((month) => {
                      const amount = Number(category.months?.[month.month]) || 0
                      const intensity = maxCategoryMonth ? Math.max(0.08, amount / maxCategoryMonth) : 0.08
                      return (
                        <button
                          key={month.month}
                          type="button"
                          className="review-heatmap-cell"
                          style={{
                            '--heat': intensity,
                            backgroundColor: amount
                              ? `color-mix(in srgb, ${category.color || GROUP_COLORS[category.group] || '#6ee7b7'} ${Math.round(intensity * 55)}%, transparent)`
                              : undefined,
                          }}
                          title={`${category.name} · ${monthLabel(month.month)}: ${formatRupiah(amount)}`}
                          onClick={() => amount && navigate(`/transactions?category_id=${category.category_id}&month=${month.month}`)}
                        >
                          {amount ? compact.format(amount) : '—'}
                        </button>
                      )
                    })}
                  </div>
                ))}
              </div>
            </div>
          </section>

          <section className="glass card review-table-card">
            <div className="card-head">
              <div><h2>Rincian bulanan</h2><p>Income, outflow, saving, dan net</p></div>
              <CalendarRange size={18} className="muted" />
            </div>
            <div className="review-table-scroll">
              <table className="review-table">
                <thead>
                  <tr><th>Bulan</th><th>Income</th><th>Expense</th><th>Bills</th><th>Saving</th><th>Net</th><th>Rate</th><th>Kategori terbesar</th></tr>
                </thead>
                <tbody>
                  {months.map((month) => (
                    <tr key={month.month} onClick={() => navigate(`/transactions?month=${month.month}`)}>
                      <td><strong>{monthLabel(month.month)}</strong><span className="tiny muted">{month.transaction_count} tx</span></td>
                      <td className="income-text">{formatRupiah(month.income)}</td>
                      <td className="expense-text">{formatRupiah(month.expense)}</td>
                      <td>{formatRupiah(month.bills)}</td>
                      <td>{formatRupiah(month.saving)}</td>
                      <td className={Number(month.net) < 0 ? 'expense-text' : 'income-text'}><strong>{formatRupiah(month.net)}</strong></td>
                      <td>{Number(month.savings_rate || 0).toFixed(1)}%</td>
                      <td className="tiny muted">{month.top_category || '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        </>
      ) : null}
    </div>
  )
}
