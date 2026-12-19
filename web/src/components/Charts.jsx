import {
  Area,
  Bar,
  CartesianGrid,
  Cell,
  ComposedChart,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { formatRupiah, formatAxisMoney } from '../lib/money.js'
import { categoryColor } from '../lib/visuals.jsx'

function ChartTooltip({ active, payload, label, labelFormatter }) {
  if (!active || !payload?.length) return null
  return (
    <div className="chart-tooltip glass">
      <span className="chart-tooltip-label">{labelFormatter ? labelFormatter(label, payload) : label}</span>
      {payload.map((entry) => (
        <span className="chart-tooltip-row" key={entry.dataKey || entry.name}>
          <span className="chart-tooltip-dot" style={{ background: entry.color }} />
          <span>{entry.name}</span>
          <strong>{formatRupiah(entry.value)}</strong>
        </span>
      ))}
    </div>
  )
}

export function DailyChart({ data = [] }) {
  const rows = data.map((item) => ({
    ...item,
    day: Number(String(item.date).slice(8, 10)),
  }))
  return (
    <div className="chart-frame" role="img" aria-label="Grafik pengeluaran harian">
      <ResponsiveContainer width="100%" height={236}>
        <ComposedChart data={rows} margin={{ top: 8, right: 4, left: -10, bottom: 0 }}>
          <defs>
            <linearGradient id="dailyExpense" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="#fb7185" stopOpacity={0.45} />
              <stop offset="100%" stopColor="#fb7185" stopOpacity={0.02} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 6" vertical={false} stroke="var(--chart-grid)" />
          <XAxis
            dataKey="day"
            tickLine={false}
            axisLine={false}
            tick={{ fill: 'var(--muted)', fontSize: 10 }}
            interval={2}
          />
          <YAxis
            tickLine={false}
            axisLine={false}
            width={58}
            tick={{ fill: 'var(--muted)', fontSize: 10 }}
            tickFormatter={formatAxisMoney}
          />
          <Tooltip
            content={<ChartTooltip labelFormatter={(label) => `Tanggal ${label}`} />}
            cursor={{ stroke: 'var(--line-strong)', strokeDasharray: '3 3' }}
          />
          <Area
            type="monotone"
            dataKey="expense"
            name="Pengeluaran"
            stroke="#fb7185"
            strokeWidth={2}
            fill="url(#dailyExpense)"
            activeDot={{ r: 4, strokeWidth: 0 }}
          />
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  )
}

export function WeeklyChart({ data = [], onSelect }) {
  return (
    <div className="chart-frame" role="img" aria-label="Grafik total pengeluaran mingguan">
      <ResponsiveContainer width="100%" height={176}>
        <ComposedChart data={data} margin={{ top: 8, right: 4, left: -12, bottom: 0 }}>
          <defs>
            <linearGradient id="weeklyBar" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="#8eb5ff" stopOpacity={0.95} />
              <stop offset="100%" stopColor="#8eb5ff" stopOpacity={0.28} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 6" vertical={false} stroke="var(--chart-grid)" />
          <XAxis dataKey="label" tickLine={false} axisLine={false} tick={{ fill: 'var(--muted)', fontSize: 10 }} />
          <YAxis
            tickLine={false}
            axisLine={false}
            width={56}
            tick={{ fill: 'var(--muted)', fontSize: 10 }}
            tickFormatter={formatAxisMoney}
          />
          <Tooltip content={<ChartTooltip labelFormatter={(label) => `Minggu ${label}`} />} cursor={{ fill: 'var(--hover)' }} />
          <Bar
            dataKey="expense"
            name="Pengeluaran"
            fill="url(#weeklyBar)"
            radius={[7, 7, 3, 3]}
            barSize={26}
            cursor={onSelect ? 'pointer' : undefined}
            onClick={(entry) => onSelect?.(entry?.payload || entry)}
          />
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  )
}

export function CategoryDonut({ categories = [], sisaLabel, onSelect }) {
  const rows = categories
    .filter((item) => Number(item.spent) > 0)
    .sort((a, b) => Number(b.spent) - Number(a.spent))
  const total = rows.reduce((sum, item) => sum + Number(item.spent || 0), 0)

  if (!rows.length) {
    return (
      <div className="donut-empty">
        <span className="donut-ring" aria-hidden="true" />
        <p>Belum ada pengeluaran bulan ini.</p>
      </div>
    )
  }

  return (
    <div className="donut-wrap">
      <div className="donut-chart">
        <ResponsiveContainer width="100%" height={190}>
          <PieChart>
            <Pie
              data={rows}
              dataKey="spent"
              nameKey="name"
              innerRadius={56}
              outerRadius={82}
              paddingAngle={2}
              stroke="none"
              cornerRadius={5}
            >
              {rows.map((entry) => (
                <Cell
                  key={entry.category_id}
                  fill={categoryColor(entry)}
                  cursor={onSelect ? 'pointer' : undefined}
                  onClick={() => onSelect?.(entry)}
                />
              ))}
            </Pie>
            <Tooltip
              content={
                <ChartTooltip
                  labelFormatter={(_, payload) => payload?.[0]?.payload?.name || 'Kategori'}
                />
              }
            />
          </PieChart>
        </ResponsiveContainer>
        <div className="donut-center">
          <span className="tiny muted">{sisaLabel || 'Total'}</span>
          <strong>{formatRupiah(total)}</strong>
          <span className="tiny muted">{rows.length} kategori</span>
        </div>
      </div>
      <ul className="donut-legend">
        {rows.slice(0, 6).map((item) => (
          <li key={item.category_id}>
            <button className="donut-legend-button" type="button" onClick={() => onSelect?.(item)} disabled={!onSelect}>
              <span className="legend-dot" style={{ background: categoryColor(item) }} />
              <span className="legend-name">{item.name}</span>
              <span className="legend-value">{formatRupiah(item.spent)}</span>
              <span className="legend-pct">{total ? Math.round((Number(item.spent) / total) * 100) : 0}%</span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  )
}
