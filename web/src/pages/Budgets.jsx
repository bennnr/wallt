import { useCallback, useEffect, useMemo, useState } from 'react'
import { ChevronLeft, ChevronRight, Copy, Percent, PiggyBank, Plus, RefreshCw, Save, Target, Trash2, TriangleAlert } from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { SkeletonRows } from '../components/Skeleton.jsx'
import { useConfirm } from '../context/ConfirmContext.jsx'
import { useToast } from '../context/ToastContext.jsx'
import { api, errorMessage } from '../lib/api.js'
import { currentMonth, monthLabel, shiftMonth } from '../lib/dates.js'
import { digitsOnly, digitsToAmount, formatDigits, formatRupiah, percentOf } from '../lib/money.js'
import { categoryColor, categoryIcon } from '../lib/visuals.jsx'

export default function Budgets() {
  const { push } = useToast()
  const confirm = useConfirm()
  const [month, setMonth] = useState(currentMonth())
  const [categories, setCategories] = useState([])
  const [budgets, setBudgets] = useState([])
  const [dashboardCategories, setDashboardCategories] = useState([])
  const [accounts, setAccounts] = useState([])
  const [base, setBase] = useState({ account_id: '', account_name: '', income: 0, total_income: 0 })
  const [values, setValues] = useState({})
  const [percents, setPercents] = useState({})
  const [modes, setModes] = useState({})
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [copying, setCopying] = useState(false)
  const [addCategory, setAddCategory] = useState('')
  const [addMode, setAddMode] = useState('fixed')
  const [addValue, setAddValue] = useState('')

  const load = useCallback(async (signal) => {
    setLoading(true)
    setError('')
    try {
      const [categoryList, result, dashboard, baseInfo, accountList] = await Promise.all([
        api.categories.list('expense', signal),
        api.budgets.list(month, signal),
        api.dashboard.get(month, undefined, signal),
        api.budgets.base(month, signal),
        api.accounts.list(signal, month),
      ])
      const list = Array.isArray(result) ? result : []
      setCategories(Array.isArray(categoryList) ? categoryList.filter((category) => !category.archived) : [])
      setBudgets(list)
      setDashboardCategories(Array.isArray(dashboard?.categories) ? dashboard.categories : [])
      setBase(baseInfo || { account_id: '', account_name: '', income: 0, total_income: 0 })
      setAccounts(Array.isArray(accountList) ? accountList.filter((account) => !account.archived) : [])
      const nextValues = {}
      const nextPercents = {}
      const nextModes = {}
      for (const item of list) {
        const key = String(item.category_id)
        if (Number(item.percent_bp) > 0) {
          nextPercents[key] = String(Number(item.percent_bp) / 100)
          nextModes[key] = 'percent'
        } else {
          nextValues[key] = String(item.amount)
          nextModes[key] = 'fixed'
        }
      }
      setValues(nextValues)
      setPercents(nextPercents)
      setModes(nextModes)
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

  const budgetByCategory = useMemo(() => {
    const map = new Map()
    for (const item of budgets) map.set(String(item.category_id), item)
    return map
  }, [budgets])

  const spentMap = useMemo(() => {
    const map = new Map()
    for (const item of budgets) map.set(String(item.category_id), Number(item.spent) || 0)
    for (const item of dashboardCategories) {
      if (item.category_id !== undefined) map.set(String(item.category_id), Number(item.spent) || 0)
    }
    return map
  }, [budgets, dashboardCategories])

  const grouped = useMemo(() => {
    const map = new Map()
    for (const category of categories) {
      const group = category.group || 'Lainnya'
      if (!map.has(group)) map.set(group, [])
      map.get(group).push(category)
    }
    return [...map.entries()]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([group, items]) => ({ group, items: items.sort((a, b) => a.name.localeCompare(b.name)) }))
  }, [categories])

  const budgetAmount = useCallback((categoryId) => {
    const key = String(categoryId)
    if (modes[key] === 'percent') {
      const percent = Number(percents[key]) || 0
      return Math.round((Number(base.income) || 0) * percent / 100)
    }
    return digitsToAmount(digitsOnly(values[key]))
  }, [modes, percents, values, base.income])

  const totals = useMemo(() => {
    let budget = 0
    let spent = 0
    let over = 0
    for (const category of categories) {
      const value = budgetAmount(category.id)
      const used = spentMap.get(String(category.id)) || 0
      budget += value
      spent += used
      if (value > 0 && used > value) over += 1
    }
    return { budget, spent, remaining: budget - spent, over }
  }, [categories, budgetAmount, spentMap])

  const percentTotal = useMemo(
    () => categories.reduce((sum, category) => (
      modes[String(category.id)] === 'percent' ? sum + (Number(percents[String(category.id)]) || 0) : sum
    ), 0),
    [categories, modes, percents],
  )

  const dirty = useMemo(() => categories.some((category) => {
    const key = String(category.id)
    const existing = budgetByCategory.get(key)
    const desiredAmount = modes[key] === 'percent' ? 0 : digitsToAmount(digitsOnly(values[key]))
    const desiredPercent = modes[key] === 'percent' ? Math.round((Number(percents[key]) || 0) * 100) : 0
    const currentAmount = existing?.percent_bp ? 0 : Number(existing?.amount) || 0
    const currentPercent = Number(existing?.percent_bp) || 0
    return desiredAmount !== currentAmount || desiredPercent !== currentPercent
  }), [categories, budgetByCategory, modes, values, percents])

  const setBudget = (categoryId, raw) => {
    const key = String(categoryId)
    setValues((current) => ({ ...current, [key]: digitsOnly(raw) }))
    setModes((current) => ({ ...current, [key]: 'fixed' }))
  }

  const setPercent = (categoryId, raw) => {
    const key = String(categoryId)
    const clean = String(raw).replace(/[^\d.]/g, '')
    const parts = clean.split('.')
    const normalized = parts.length > 1 ? `${parts[0]}.${parts.slice(1).join('').slice(0, 2)}` : parts[0]
    setPercents((current) => ({ ...current, [key]: normalized }))
    setModes((current) => ({ ...current, [key]: 'percent' }))
  }

  const setMode = (categoryId, mode) => {
    const key = String(categoryId)
    setModes((current) => ({ ...current, [key]: mode }))
  }

  const save = async () => {
    setSaving(true)
    setError('')
    try {
      const items = []
      const deletes = []
      for (const category of categories) {
        const key = String(category.id)
        const existing = budgetByCategory.get(key)
        const amount = modes[key] === 'percent' ? 0 : digitsToAmount(digitsOnly(values[key]))
        const percentBP = modes[key] === 'percent' ? Math.round((Number(percents[key]) || 0) * 100) : 0
        if (amount > 0 || percentBP > 0) {
          items.push({ category_id: category.id, amount, percent_bp: percentBP })
        } else if (existing?.id) {
          deletes.push(existing.id)
        }
      }
      if (items.length) await api.budgets.bulk({ month, items })
      for (const id of deletes) await api.budgets.remove(id)
      push(`Budget ${monthLabel(month)} disimpan.`)
      await load()
    } catch (err) {
      setError(errorMessage(err))
      push(errorMessage(err), 'error')
    } finally {
      setSaving(false)
    }
  }

  const copyPrevious = async () => {
    setCopying(true)
    try {
      const previous = shiftMonth(month, -1)
      const result = await api.budgets.list(previous)
      const list = Array.isArray(result) ? result : []
      if (!list.length) {
        push(`Tidak ada budget pada ${monthLabel(previous)}.`, 'info')
        return
      }
      const nextValues = {}
      const nextPercents = {}
      const nextModes = {}
      for (const item of list) {
        const key = String(item.category_id)
        if (Number(item.percent_bp) > 0) {
          nextPercents[key] = String(Number(item.percent_bp) / 100)
          nextModes[key] = 'percent'
        } else {
          nextValues[key] = String(item.amount)
          nextModes[key] = 'fixed'
        }
      }
      setValues(nextValues)
      setPercents(nextPercents)
      setModes(nextModes)
      push(`Budget ${monthLabel(previous)} dimuat. Tekan simpan untuk menerapkan.`, 'info')
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setCopying(false)
    }
  }

  const removeBudget = async (category) => {
    const existing = budgetByCategory.get(String(category.id))
    if (!existing?.id) return
    const ok = await confirm({
      title: 'Hapus budget?',
      message: `Budget ${category.name} pada ${monthLabel(month)} akan dihapus. Transaksi tidak terhapus.`,
      confirmLabel: 'Hapus budget',
      danger: true,
    })
    if (!ok) return
    try {
      await api.budgets.remove(existing.id)
      push(`Budget ${category.name} dihapus.`)
      await load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const changeBase = async (accountId) => {
    if (!accountId) return
    try {
      await api.budgets.setBase({ account_id: Number(accountId) })
      await load()
      push('Akun pemasukan utama diperbarui.')
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const addBudget = async () => {
    if (!addCategory) return
    const amount = addMode === 'fixed' ? digitsToAmount(digitsOnly(addValue)) : 0
    const percentBP = addMode === 'percent' ? Math.round((Number(addValue) || 0) * 100) : 0
    if (amount <= 0 && percentBP <= 0) {
      push('Isi nominal atau persentase budget.', 'error')
      return
    }
    try {
      await api.budgets.upsert({
        month,
        category_id: Number(addCategory),
        amount,
        percent_bp: percentBP,
      })
      setAddCategory('')
      setAddValue('')
      push('Budget baru ditambahkan.')
      await load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const unbudgeted = useMemo(
    () => categories.filter((category) => !budgetByCategory.has(String(category.id))),
    [categories, budgetByCategory],
  )

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Batas belanja"
        title="Budget"
        subtitle="Tentukan plafon tetap atau persentase dari akun pemasukan utama."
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
            <button className="icon-button ghost" type="button" aria-label="Muat ulang" onClick={() => load()} disabled={loading}>
              <RefreshCw size={16} className={loading ? 'spin' : ''} />
            </button>
          </div>
        }
      />

      {error ? <ErrorState message={error} onRetry={() => load()} /> : null}

      <section className="budget-base-strip glass">
        <label className="budget-base-account">
          <span className="tiny muted">Akun pemasukan utama</span>
          <select className="input compact-select" value={base.account_id || ''} onChange={(event) => changeBase(event.target.value)}>
            <option value="">Pilih akun</option>
            {accounts.map((account) => (
              <option key={account.id} value={account.id}>{account.name}</option>
            ))}
          </select>
        </label>
        <div>
          <span className="tiny muted">Pemasukan basis</span>
          <strong>{formatRupiah(base.income)}</strong>
        </div>
        <div>
          <span className="tiny muted">Dialokasikan %</span>
          <strong>{percentTotal}%</strong>
        </div>
        <div>
          <span className="tiny muted">Total pemasukan bulan ini</span>
          <strong>{formatRupiah(base.total_income)}</strong>
        </div>
      </section>

      <section className="budget-summary-grid">
        <div className="glass budget-summary">
          <span className="summary-icon tone-accent"><Target size={17} /></span>
          <span className="tiny muted">Total budget</span>
          <strong>{formatRupiah(totals.budget)}</strong>
          <span className="tiny muted">{categories.length} kategori</span>
        </div>
        <div className="glass budget-summary">
          <span className="summary-icon tone-negative"><PiggyBank size={17} /></span>
          <span className="tiny muted">Terpakai</span>
          <strong>{formatRupiah(totals.spent)}</strong>
          <div className="progress-track">
            <span
              className={`progress-fill${totals.budget && totals.spent > totals.budget ? ' over' : ''}`}
              style={{ width: `${Math.min(100, percentOf(totals.spent, totals.budget))}%`, '--progress-color': '#8eb5ff' }}
            />
          </div>
        </div>
        <div className="glass budget-summary">
          <span className="summary-icon tone-positive"><Save size={17} /></span>
          <span className="tiny muted">Sisa</span>
          <strong className={totals.remaining < 0 ? 'expense-text' : 'income-text'}>{formatRupiah(totals.remaining)}</strong>
          <span className="tiny muted">{totals.remaining < 0 ? 'Melebihi total budget' : 'Masih tersedia'}</span>
        </div>
        <div className="glass budget-summary">
          <span className="summary-icon tone-warning"><TriangleAlert size={17} /></span>
          <span className="tiny muted">Kategori over</span>
          <strong>{totals.over}</strong>
          <span className="tiny muted">Dari {categories.filter((category) => budgetAmount(category.id) > 0).length} berbudget</span>
        </div>
      </section>

      <div className="budget-toolbar">
        <div className="tiny muted">{monthLabel(month)} · {dirty ? 'Ada perubahan belum disimpan' : 'Semua perubahan tersimpan'}</div>
        <div className="budget-toolbar-actions">
          <button className="btn ghost sm" type="button" onClick={copyPrevious} disabled={copying}>
            <Copy size={14} /> {copying ? 'Memuat…' : 'Salin bulan lalu'}
          </button>
          <button className="btn primary sm" type="button" onClick={save} disabled={saving || !dirty}>
            <Save size={14} /> {saving ? 'Menyimpan…' : 'Simpan budget'}
          </button>
        </div>
      </div>

      {unbudgeted.length ? (
        <section className="budget-add-form glass">
          <div className="budget-add-head">
            <div>
              <strong>Tambah budget baru</strong>
              <span className="tiny muted">Buat baris budget tanpa menunggu bulan berikutnya.</span>
            </div>
          </div>
          <div className="budget-add-fields">
            <select className="input" value={addCategory} onChange={(event) => setAddCategory(event.target.value)}>
              <option value="">Pilih kategori</option>
              {unbudgeted.map((category) => (
                <option key={category.id} value={category.id}>{category.name}</option>
              ))}
            </select>
            <select className="input" value={addMode} onChange={(event) => setAddMode(event.target.value)}>
              <option value="fixed">Nominal tetap</option>
              <option value="percent">Persentase pemasukan</option>
            </select>
            <span className="input-affix budget-add-value">
              {addMode === 'fixed' ? <span>Rp</span> : null}
              <input
                className="input"
                inputMode="decimal"
                placeholder={addMode === 'percent' ? '10' : '0'}
                value={addMode === 'fixed' ? formatDigits(digitsOnly(addValue)) : addValue}
                onChange={(event) => setAddValue(addMode === 'fixed' ? digitsOnly(event.target.value) : event.target.value)}
              />
              {addMode === 'percent' ? <span>%</span> : null}
            </span>
            <button className="btn primary sm" type="button" onClick={addBudget} disabled={!addCategory}>
              <Plus size={14} /> Tambah
            </button>
          </div>
        </section>
      ) : null}

      {loading && !categories.length ? (
        <div className="glass card"><SkeletonRows rows={8} /></div>
      ) : null}

      {!loading && !categories.length ? (
        <div className="glass card">
          <EmptyState
            icon={Target}
            title="Belum ada kategori pengeluaran"
            message="Tambahkan kategori di Pengaturan sebelum menyusun budget."
          />
        </div>
      ) : null}

      <div className="budget-groups">
        {grouped.map(({ group, items }) => (
          <section className="glass card budget-group" key={group}>
            <div className="card-head">
              <div>
                <h2>{group}</h2>
                <p>{items.length} kategori</p>
              </div>
              <span className="tiny muted">
                {formatRupiah(items.reduce((sum, category) => sum + budgetAmount(category.id), 0))}
              </span>
            </div>
            <div className="budget-rows">
              {items.map((category) => {
                const key = String(category.id)
                const mode = modes[key] || 'fixed'
                const amount = budgetAmount(category.id)
                const spent = spentMap.get(key) || 0
                const pct = amount ? Math.round((spent / amount) * 100) : 0
                const over = amount > 0 && spent > amount
                const Icon = categoryIcon(category)
                const existing = budgetByCategory.get(key)
                return (
                  <div className={`budget-row${over ? ' over' : ''}`} key={category.id}>
                    <span className="budget-cat-icon" style={{ '--accent': categoryColor(category) }}><Icon size={16} /></span>
                    <div className="budget-row-main">
                      <div className="budget-row-head">
                        <span className="budget-cat-name">{category.name}</span>
                        <span className="budget-row-spent">
                          {formatRupiah(spent)} {amount ? <span className="muted">/ {formatRupiah(amount)}</span> : <span className="muted">tanpa budget</span>}
                        </span>
                      </div>
                      <div className="budget-row-controls">
                        <div className="progress-track">
                          <span
                            className={`progress-fill${over ? ' over' : ''}`}
                            style={{ width: `${Math.min(100, pct)}%`, '--progress-color': categoryColor(category) }}
                          />
                        </div>
                        <div className="budget-mode-toggle" role="group" aria-label={`Mode budget ${category.name}`}>
                          <button type="button" className={mode === 'fixed' ? 'active' : ''} onClick={() => setMode(category.id, 'fixed')}>Rp</button>
                          <button type="button" className={mode === 'percent' ? 'active' : ''} onClick={() => setMode(category.id, 'percent')}><Percent size={12} /></button>
                        </div>
                        {mode === 'fixed' ? (
                          <label className="budget-input-wrap">
                            <span className="sr-only">Budget {category.name}</span>
                            <span className="budget-currency">Rp</span>
                            <input
                              className="input budget-input"
                              inputMode="numeric"
                              placeholder="0"
                              value={formatDigits(digitsOnly(values[key]))}
                              onChange={(event) => setBudget(category.id, event.target.value)}
                            />
                          </label>
                        ) : (
                          <label className="budget-input-wrap">
                            <span className="sr-only">Persentase budget {category.name}</span>
                            <input
                              className="input budget-input"
                              inputMode="decimal"
                              placeholder="10"
                              value={percents[key] || ''}
                              onChange={(event) => setPercent(category.id, event.target.value)}
                            />
                            <span className="budget-currency">%</span>
                          </label>
                        )}
                        {existing?.id ? (
                          <button className="icon-button ghost budget-delete" type="button" aria-label={`Hapus budget ${category.name}`} onClick={() => removeBudget(category)}>
                            <Trash2 size={15} />
                          </button>
                        ) : null}
                      </div>
                      <div className="budget-row-foot">
                        <span>{amount ? `${pct}% terpakai` : 'Belum dianggarkan'}</span>
                        <span className={over ? 'expense-text' : ''}>
                          {amount ? (over ? `Lewat ${formatRupiah(spent - amount)}` : `Sisa ${formatRupiah(amount - spent)}`) : `Terpakai ${formatRupiah(spent)}`}
                        </span>
                      </div>
                    </div>
                  </div>
                )
              })}
            </div>
          </section>
        ))}
      </div>

      {dirty ? (
        <div className="sticky-save glass">
          <span>Perubahan belum disimpan</span>
          <button className="btn primary sm" type="button" onClick={save} disabled={saving}>
            <Save size={14} /> {saving ? 'Menyimpan…' : 'Simpan'}
          </button>
        </div>
      ) : null}
    </div>
  )
}
