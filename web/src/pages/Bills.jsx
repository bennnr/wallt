import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  CalendarClock,
  Check,
  ChevronLeft,
  ChevronRight,
  Pencil,
  Plus,
  ReceiptText,
  RefreshCw,
  RotateCcw,
  Trash2,
} from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import Modal from '../components/Modal.jsx'
import BillPayModal from '../components/BillPayModal.jsx'
import Money from '../components/Money.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { SkeletonRows } from '../components/Skeleton.jsx'
import { useConfirm } from '../context/ConfirmContext.jsx'
import { useToast } from '../context/ToastContext.jsx'
import { api, errorMessage } from '../lib/api.js'
import { currentMonth, monthLabel, nextDueLabel, shiftMonth } from '../lib/dates.js'
import { digitsOnly, digitsToAmount, formatDigits, formatRupiah } from '../lib/money.js'
import { BILL_STATUS, categoryColor, categoryIcon } from '../lib/visuals.jsx'

const RECURRENCE = {
  monthly: 'Bulanan',
  weekly: 'Mingguan',
  yearly: 'Tahunan',
  once: 'Sekali',
}

function BillForm({ open, onClose, initial, month, accounts, categories, onSaved }) {
  const { push } = useToast()
  const [form, setForm] = useState({
    name: '', amount: '', category_id: '', account_id: '', due_day: '1', recurrence: 'monthly', active: true, notes: '',
  })
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!open) return
    setError('')
    setSaving(false)
    setForm({
      name: initial?.name || '',
      amount: initial ? String(initial.amount ?? '') : '',
      category_id: initial?.category_id || initial?.category?.id || '',
      account_id: initial?.account_id || initial?.account?.id || '',
      due_day: String(initial?.due_day ?? 1),
      recurrence: initial?.recurrence || 'monthly',
      active: initial ? Boolean(initial.active) : true,
      notes: initial?.notes || '',
    })
  }, [open, initial])

  const set = (field, value) => setForm((current) => ({ ...current, [field]: value }))

  const submit = async (event) => {
    event.preventDefault()
    if (!form.name.trim()) return setError('Nama tagihan wajib diisi.')
    const amount = digitsToAmount(digitsOnly(form.amount))
    if (amount <= 0) return setError('Nominal harus lebih dari nol.')
    if (!form.category_id) return setError('Pilih kategori.')
    if (!form.account_id) return setError('Pilih akun pembayaran.')
    const dueDay = Number(form.due_day)
    if (!Number.isInteger(dueDay) || dueDay < 1 || dueDay > 31) return setError('Tanggal jatuh tempo harus 1–31.')
    setSaving(true)
    setError('')
    try {
      const payload = {
        name: form.name.trim(),
        amount,
        category_id: Number(form.category_id),
        account_id: Number(form.account_id),
        due_day: dueDay,
        recurrence: form.recurrence,
        active: form.active,
        notes: form.notes.trim(),
      }
      if (initial?.id) await api.bills.update(initial.id, payload)
      else await api.bills.create(payload)
      push(initial?.id ? 'Tagihan diperbarui.' : 'Tagihan ditambahkan.')
      onSaved?.()
      onClose?.()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={initial?.id ? 'Ubah tagihan' : 'Tagihan baru'}
      description={month ? `Berlaku untuk ${monthLabel(month)} dan periode berikutnya.` : ''}
      size="md"
      footer={
        <>
          <button className="btn ghost" type="button" onClick={onClose}>Batal</button>
          <button className="btn primary" type="submit" form="bill-form" disabled={saving}>
            {saving ? 'Menyimpan…' : 'Simpan tagihan'}
          </button>
        </>
      }
    >
      <form className="stack-form" id="bill-form" onSubmit={submit}>
        {error ? <div className="form-error" role="alert">{error}</div> : null}
        <label className="field">
          <span className="field-label">Nama tagihan</span>
          <input className="input" value={form.name} maxLength={80} placeholder="mis. PLN, Wifi, Gym" onChange={(event) => set('name', event.target.value)} data-autofocus />
        </label>
        <div className="field-grid">
          <label className="field">
            <span className="field-label">Nominal</span>
            <span className="input-affix">
              <span>Rp</span>
              <input className="input" inputMode="numeric" value={formatDigits(digitsOnly(form.amount))} onChange={(event) => set('amount', digitsOnly(event.target.value))} />
            </span>
          </label>
          <label className="field">
            <span className="field-label">Jatuh tempo (tanggal)</span>
            <input className="input" inputMode="numeric" value={form.due_day} onChange={(event) => set('due_day', digitsOnly(event.target.value))} />
          </label>
        </div>
        <div className="field-grid">
          <label className="field">
            <span className="field-label">Kategori</span>
            <select className="input" value={form.category_id} onChange={(event) => set('category_id', event.target.value)}>
              <option value="">Pilih kategori</option>
              {categories.map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}
            </select>
          </label>
          <label className="field">
            <span className="field-label">Akun pembayaran</span>
            <select className="input" value={form.account_id} onChange={(event) => set('account_id', event.target.value)}>
              <option value="">Pilih akun</option>
              {accounts.filter((account) => !account.archived).map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}
            </select>
          </label>
        </div>
        <div className="field-grid">
          <label className="field">
            <span className="field-label">Pengulangan</span>
            <select className="input" value={form.recurrence} onChange={(event) => set('recurrence', event.target.value)}>
              {Object.entries(RECURRENCE).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select>
          </label>
          <label className="toggle-row inline-toggle">
            <span>
              <strong>Aktif</strong>
              <span className="tiny muted">Tampil di dashboard</span>
            </span>
            <input type="checkbox" role="switch" checked={form.active} onChange={(event) => set('active', event.target.checked)} />
          </label>
        </div>
        <label className="field">
          <span className="field-label">Catatan <span className="muted tiny">(opsional)</span></span>
          <textarea className="input" rows={2} maxLength={280} value={form.notes} onChange={(event) => set('notes', event.target.value)} />
        </label>
      </form>
    </Modal>
  )
}

export default function Bills() {
  const { push } = useToast()
  const confirm = useConfirm()
  const [month, setMonth] = useState(currentMonth())
  const [bills, setBills] = useState([])
  const [accounts, setAccounts] = useState([])
  const [categories, setCategories] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [payBill, setPayBill] = useState(null)
  const [showInactive, setShowInactive] = useState(false)

  const load = useCallback(async (signal) => {
    setLoading(true)
    setError('')
    try {
      const [billList, accountList, categoryList] = await Promise.all([
        api.bills.list(month, signal),
        api.accounts.list(signal),
        api.categories.list(undefined, signal),
      ])
      setBills(Array.isArray(billList) ? billList : [])
      setAccounts(Array.isArray(accountList) ? accountList : [])
      setCategories(Array.isArray(categoryList) ? categoryList.filter((category) => category.kind === 'expense' && !category.archived) : [])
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

  const order = { overdue: 0, due: 1, unpaid: 2, paid: 3 }
  const visibleBills = useMemo(
    () => [...bills]
      .filter((bill) => showInactive || bill.active !== false)
      .sort((a, b) => (order[a.status] ?? 9) - (order[b.status] ?? 9) || a.due_day - b.due_day || a.name.localeCompare(b.name)),
    [bills, showInactive],
  )

  const stats = useMemo(() => {
    const active = bills.filter((bill) => bill.active !== false)
    return {
      total: active.reduce((sum, bill) => sum + (Number(bill.amount) || 0), 0),
      paid: active.filter((bill) => bill.status === 'paid').length,
      unpaid: active.filter((bill) => bill.status !== 'paid').length,
      overdue: active.filter((bill) => bill.status === 'overdue').length,
    }
  }, [bills])

  const unpay = async (bill) => {
    const ok = await confirm({
      title: `Batalkan pembayaran ${bill.name}?`,
      message: `Transaksi pembayaran ${monthLabel(month)} akan dihapus dan status kembali belum lunas.`,
      confirmLabel: 'Batalkan bayar',
      danger: true,
    })
    if (!ok) return
    try {
      await api.bills.unpay(bill.id, { month })
      push('Pembayaran dibatalkan.')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const toggleActive = async (bill) => {
    try {
      await api.bills.update(bill.id, { active: !bill.active })
      push(bill.active ? 'Tagihan dinonaktifkan.' : 'Tagihan diaktifkan.')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const remove = async (bill) => {
    const ok = await confirm({
      title: 'Hapus tagihan?',
      message: `${bill.name} akan dihapus dari daftar. Pembayaran lama tetap tersimpan sebagai transaksi.`,
      confirmLabel: 'Hapus',
      danger: true,
    })
    if (!ok) return
    try {
      await api.bills.remove(bill.id)
      push('Tagihan dihapus.')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Rutin"
        title="Tagihan"
        subtitle="Pantau jatuh tempo, tandai lunas, dan batalkan jika salah bayar."
        actions={
          <>
            <div className="month-switcher glass">
              <button className="icon-button ghost" type="button" aria-label="Bulan sebelumnya" onClick={() => setMonth(shiftMonth(month, -1))}><ChevronLeft size={18} /></button>
              <label className="month-input-label">
                <span className="sr-only">Pilih bulan</span>
                <input type="month" className="month-input" value={month} onChange={(event) => setMonth(event.target.value || currentMonth())} />
              </label>
              <button className="icon-button ghost" type="button" aria-label="Bulan berikutnya" onClick={() => setMonth(shiftMonth(month, 1))}><ChevronRight size={18} /></button>
              <button className="icon-button ghost" type="button" aria-label="Muat ulang" onClick={() => load()} disabled={loading}><RefreshCw size={16} className={loading ? 'spin' : ''} /></button>
            </div>
            <button className="btn primary" type="button" onClick={() => { setEditing(null); setFormOpen(true) }}>
              <Plus size={16} /> Tagihan
            </button>
          </>
        }
      />

      {error ? <ErrorState message={error} onRetry={() => load()} /> : null}

      <section className="bill-summary-grid">
        <div className="glass budget-summary">
          <span className="tiny muted">Total tagihan aktif</span>
          <strong>{formatRupiah(stats.total)}</strong>
          <span className="tiny muted">{monthLabel(month)}</span>
        </div>
        <div className="glass budget-summary">
          <span className="tiny muted">Sudah lunas</span>
          <strong className="income-text">{stats.paid}</strong>
          <span className="tiny muted">dari {stats.paid + stats.unpaid} tagihan</span>
        </div>
        <div className="glass budget-summary">
          <span className="tiny muted">Belum lunas</span>
          <strong>{stats.unpaid}</strong>
          <span className="tiny muted">perlu perhatian</span>
        </div>
        <div className="glass budget-summary">
          <span className="tiny muted">Terlambat</span>
          <strong className={stats.overdue ? 'expense-text' : ''}>{stats.overdue}</strong>
          <span className="tiny muted">lewat jatuh tempo</span>
        </div>
      </section>

      <div className="list-summary">
        <div><strong>{visibleBills.length}</strong> tagihan ditampilkan</div>
        <label className="filter-check">
          <input type="checkbox" checked={showInactive} onChange={(event) => setShowInactive(event.target.checked)} />
          Tampilkan nonaktif
        </label>
      </div>

      {loading && !bills.length ? (
        <div className="glass card"><SkeletonRows rows={6} /></div>
      ) : null}

      {!loading && !visibleBills.length ? (
        <div className="glass card">
          <EmptyState
            icon={ReceiptText}
            title={bills.length ? 'Tidak ada tagihan aktif' : 'Belum ada tagihan'}
            message={bills.length ? 'Aktifkan tagihan lama atau tambahkan yang baru.' : 'Tambahkan listrik, air, internet, atau langganan agar tidak terlewat.'}
            action={<button className="btn primary sm" type="button" onClick={() => { setEditing(null); setFormOpen(true) }}><Plus size={15} /> Tagihan baru</button>}
          />
        </div>
      ) : null}

      {visibleBills.length ? (
        <div className="bill-list">
          {visibleBills.map((bill) => {
            const status = BILL_STATUS[bill.status] || BILL_STATUS.unpaid
            const category = bill.category || categories.find((item) => String(item.id) === String(bill.category_id))
            const account = bill.account || accounts.find((item) => String(item.id) === String(bill.account_id))
            const Icon = categoryIcon(category)
            return (
              <article className={`glass bill-row${bill.active === false ? ' inactive' : ''}`} key={bill.id}>
                <span className="bill-icon" style={{ '--accent': categoryColor(category) }}><Icon size={18} /></span>
                <div className="bill-main">
                  <div className="bill-title-line">
                    <strong>{bill.name}</strong>
                    <span className={`status-pill status-${bill.status || 'unpaid'}`}>{status.label}</span>
                    {bill.active === false ? <span className="chip muted">Nonaktif</span> : null}
                    {bill.notes ? <span className="bill-notes" title={bill.notes}>· {bill.notes}</span> : null}
                  </div>
                  <div className="bill-meta-line">
                    <span><CalendarClock size={13} /> Jatuh tempo tgl {bill.due_day}</span>
                    <span>{RECURRENCE[bill.recurrence] || bill.recurrence}</span>
                    <span>{category?.name || 'Tanpa kategori'}</span>
                    <span>{account?.name || 'Akun default'}</span>
                    <span className="bill-next">{nextDueLabel(bill)}</span>
                  </div>
                </div>
                <div className="bill-amount">
                  <Money value={bill.amount} />
                  {bill.paid_at ? <span className="tiny muted">Dibayar {String(bill.paid_at).slice(0, 10)}</span> : null}
                </div>
                <div className="bill-actions">
                  {bill.status === 'paid' ? (
                    <button className="btn ghost sm" type="button" onClick={() => unpay(bill)} title="Batalkan pembayaran">
                      <RotateCcw size={14} /> Batal
                    </button>
                  ) : (
                    <button className="btn primary sm" type="button" onClick={() => setPayBill(bill)} disabled={bill.active === false}>
                      <Check size={14} /> Bayar
                    </button>
                  )}
                  <button className="icon-button ghost" type="button" onClick={() => { setEditing(bill); setFormOpen(true) }} aria-label={`Ubah ${bill.name}`} title="Ubah"><Pencil size={15} /></button>
                  <button className="icon-button ghost" type="button" onClick={() => toggleActive(bill)} aria-label={bill.active ? `Nonaktifkan ${bill.name}` : `Aktifkan ${bill.name}`} title={bill.active ? 'Nonaktifkan' : 'Aktifkan'}>
                    {bill.active ? <span className="mini-switch on" aria-hidden="true" /> : <span className="mini-switch" aria-hidden="true" />}
                  </button>
                  <button className="icon-button ghost danger-text" type="button" onClick={() => remove(bill)} aria-label={`Hapus ${bill.name}`} title="Hapus"><Trash2 size={15} /></button>
                </div>
              </article>
            )
          })}
        </div>
      ) : null}

      <BillForm
        open={formOpen}
        onClose={() => { setFormOpen(false); setEditing(null) }}
        initial={editing}
        month={month}
        accounts={accounts}
        categories={categories}
        onSaved={load}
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
