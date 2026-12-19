import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Archive,
  ArchiveRestore,
  ArrowLeftRight,
  ChevronDown,
  Layers3,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
  WalletCards,
} from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import Modal from '../components/Modal.jsx'
import Money from '../components/Money.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { SkeletonCard } from '../components/Skeleton.jsx'
import { useConfirm } from '../context/ConfirmContext.jsx'
import { useToast } from '../context/ToastContext.jsx'
import { api, errorMessage } from '../lib/api.js'
import { currentMonth, monthLabel, todayISO } from '../lib/dates.js'
import { digitsOnly, digitsToAmount, formatDigits, formatRupiah } from '../lib/money.js'
import { ACCOUNT_TYPES, accountMeta } from '../lib/visuals.jsx'

const COLORS = ['#7dd3fc', '#5eead4', '#c4b5fd', '#fca5a5', '#fcd34d', '#f9a8d4', '#86efac', '#93c5fd']
const TYPE_KEYS = Object.keys(ACCOUNT_TYPES)

function AccountForm({ open, onClose, initial, onSaved }) {
  const { push } = useToast()
  const [form, setForm] = useState({ name: '', type: 'bank', institution: '', color: COLORS[0], sort_order: '' })
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!open) return
    setError('')
    setSaving(false)
    setForm({
      name: initial?.name || '',
      type: initial?.type || 'bank',
      institution: initial?.institution || '',
      color: initial?.color || COLORS[0],
      sort_order: initial ? String(initial.sort_order ?? '') : '',
    })
  }, [open, initial])

  const set = (field, value) => setForm((current) => ({ ...current, [field]: value }))

  const submit = async (event) => {
    event.preventDefault()
    if (!form.name.trim()) {
      setError('Nama akun wajib diisi.')
      return
    }
    setSaving(true)
    setError('')
    const payload = {
      name: form.name.trim(),
      type: form.type,
      institution: form.institution.trim(),
      color: form.color,
    }
    if (form.sort_order !== '') payload.sort_order = Number(form.sort_order)
    try {
      if (initial?.id) await api.accounts.update(initial.id, payload)
      else await api.accounts.create(payload)
      push(initial?.id ? 'Akun diperbarui.' : 'Akun ditambahkan.')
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
      title={initial?.id ? 'Ubah akun' : 'Tambah akun'}
      description="Akun dipakai untuk mencatat pemasukan dan pengeluaran per bulan."
      size="md"
      footer={
        <>
          <button className="btn ghost" type="button" onClick={onClose}>Batal</button>
          <button className="btn primary" type="submit" form="account-form" disabled={saving}>
            {saving ? 'Menyimpan…' : initial?.id ? 'Simpan' : 'Tambah akun'}
          </button>
        </>
      }
    >
      <form className="stack-form" id="account-form" onSubmit={submit}>
        {error ? <div className="form-error" role="alert">{error}</div> : null}
        <div className="field-grid">
          <label className="field">
            <span className="field-label">Nama akun</span>
            <input className="input" value={form.name} maxLength={80} onChange={(event) => set('name', event.target.value)} data-autofocus />
          </label>
          <label className="field">
            <span className="field-label">Jenis</span>
            <select className="input" value={form.type} onChange={(event) => set('type', event.target.value)}>
              {TYPE_KEYS.map((key) => <option key={key} value={key}>{ACCOUNT_TYPES[key].label}</option>)}
            </select>
          </label>
        </div>
        <label className="field">
          <span className="field-label">Institusi</span>
          <input className="input" value={form.institution} maxLength={80} placeholder="mis. BCA, GoPay, dompet" onChange={(event) => set('institution', event.target.value)} />
        </label>
        <div className="field">
          <span className="field-label">Warna</span>
          <div className="swatch-row">
            {COLORS.map((color) => (
              <button
                key={color}
                type="button"
                className={`swatch${form.color === color ? ' active' : ''}`}
                style={{ '--swatch': color }}
                onClick={() => set('color', color)}
                aria-label={`Pilih warna ${color}`}
                aria-pressed={form.color === color}
              />
            ))}
          </div>
        </div>
        <label className="field">
          <span className="field-label">Urutan tampil <span className="muted tiny">(opsional)</span></span>
          <input className="input" inputMode="numeric" value={form.sort_order} onChange={(event) => set('sort_order', digitsOnly(event.target.value))} placeholder="0" />
        </label>
      </form>
    </Modal>
  )
}

function TransferForm({ open, onClose, accounts, onSaved, initialFromId }) {
  const { push } = useToast()
  const [fromId, setFromId] = useState('')
  const [toId, setToId] = useState('')
  const [amount, setAmount] = useState('')
  const [date, setDate] = useState(todayISO())
  const [note, setNote] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const active = accounts.filter((account) => !account.archived)

  useEffect(() => {
    if (!open) return
    const preferred = active.find((account) => String(account.id) === String(initialFromId))
    const from = preferred || active[0]
    const to = active.find((account) => String(account.id) !== String(from?.id))
    setFromId(from?.id || '')
    setToId(to?.id || '')
    setAmount('')
    setDate(todayISO())
    setNote('')
    setError('')
    setSaving(false)
  }, [open, accounts, initialFromId])

  const submit = async (event) => {
    event.preventDefault()
    const value = digitsToAmount(digitsOnly(amount))
    if (!fromId || !toId) {
      setError('Pilih akun asal dan tujuan.')
      return
    }
    if (String(fromId) === String(toId)) {
      setError('Akun asal dan tujuan harus berbeda.')
      return
    }
    if (value <= 0) {
      setError('Nominal harus lebih dari nol.')
      return
    }
    setSaving(true)
    setError('')
    try {
      await api.accounts.transfer(fromId, { to_account_id: Number(toId), amount: value, date, note: note.trim() })
      push('Transfer dicatat.')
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
      title="Transfer antar akun"
      description="Transfer tidak dihitung sebagai pengeluaran."
      size="sm"
      footer={
        <>
          <button className="btn ghost" type="button" onClick={onClose}>Batal</button>
          <button className="btn primary" type="submit" form="transfer-form" disabled={saving}>
            {saving ? 'Memproses…' : 'Transfer'}
          </button>
        </>
      }
    >
      <form className="stack-form" id="transfer-form" onSubmit={submit}>
        {error ? <div className="form-error" role="alert">{error}</div> : null}
        <div className="transfer-route">
          <label className="field">
            <span className="field-label">Dari</span>
            <select className="input" value={fromId} onChange={(event) => setFromId(event.target.value)}>
              <option value="">Pilih akun</option>
              {active.map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}
            </select>
          </label>
          <span className="transfer-arrow"><ArrowLeftRight size={17} /></span>
          <label className="field">
            <span className="field-label">Ke</span>
            <select className="input" value={toId} onChange={(event) => setToId(event.target.value)}>
              <option value="">Pilih akun</option>
              {active.map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}
            </select>
          </label>
        </div>
        <div className="field-grid">
          <label className="field">
            <span className="field-label">Nominal</span>
            <span className="input-affix">
              <span>Rp</span>
              <input className="input" inputMode="numeric" value={formatDigits(digitsOnly(amount))} onChange={(event) => setAmount(digitsOnly(event.target.value))} data-autofocus />
            </span>
          </label>
          <label className="field">
            <span className="field-label">Tanggal</span>
            <input type="date" className="input" value={date} onChange={(event) => setDate(event.target.value)} />
          </label>
        </div>
        <label className="field">
          <span className="field-label">Catatan</span>
          <input className="input" maxLength={200} value={note} onChange={(event) => setNote(event.target.value)} placeholder="mis. pindah ke tabungan" />
        </label>
      </form>
    </Modal>
  )
}

function AllocationForm({ open, onClose, initial, accounts, onSaved }) {
  const { push } = useToast()
  const [form, setForm] = useState({ name: '', kind: 'percent', value: '', target_account_id: '', priority: '0', active: true })
  const [percent, setPercent] = useState('')
  const [fixed, setFixed] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!open) return
    setError('')
    setSaving(false)
    setForm({
      name: initial?.name || '',
      kind: initial?.kind || 'percent',
      value: initial ? String(initial.value) : '',
      target_account_id: initial?.target_account_id || '',
      priority: initial ? String(initial.priority ?? 0) : '0',
      active: initial ? Boolean(initial.active) : true,
    })
    if (initial?.kind === 'percent') setPercent(String((Number(initial.value) || 0) / 100))
    else setPercent('')
    if (initial?.kind === 'fixed') setFixed(String(initial.value ?? ''))
    else setFixed('')
  }, [open, initial])

  const submit = async (event) => {
    event.preventDefault()
    if (!form.name.trim()) return setError('Nama aturan wajib diisi.')
    if (!form.target_account_id) return setError('Pilih akun tujuan.')
    let value
    if (form.kind === 'percent') {
      const parsed = Number(String(percent).replace(',', '.'))
      if (!Number.isFinite(parsed) || parsed <= 0 || parsed > 100) return setError('Persentase harus antara 0 dan 100.')
      value = Math.round(parsed * 100)
    } else {
      value = digitsToAmount(digitsOnly(fixed))
      if (value <= 0) return setError('Nominal tetap harus lebih dari nol.')
    }
    setSaving(true)
    setError('')
    try {
      const payload = {
        name: form.name.trim(),
        kind: form.kind,
        value,
        target_account_id: Number(form.target_account_id),
        priority: Number(form.priority) || 0,
        active: form.active,
      }
      if (initial?.id) await api.allocations.update(initial.id, payload)
      else await api.allocations.create(payload)
      push(initial?.id ? 'Aturan alokasi diperbarui.' : 'Aturan alokasi ditambahkan.')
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
      title={initial?.id ? 'Ubah aturan alokasi' : 'Aturan alokasi baru'}
      description="Alokasi memecah pemasukan ke akun tujuan dalam satu klik."
      size="sm"
      footer={
        <>
          <button className="btn ghost" type="button" onClick={onClose}>Batal</button>
          <button className="btn primary" type="submit" form="allocation-form" disabled={saving}>
            {saving ? 'Menyimpan…' : 'Simpan aturan'}
          </button>
        </>
      }
    >
      <form className="stack-form" id="allocation-form" onSubmit={submit}>
        {error ? <div className="form-error" role="alert">{error}</div> : null}
        <label className="field">
          <span className="field-label">Nama aturan</span>
          <input className="input" value={form.name} maxLength={80} placeholder="mis. Tabungan 20%" onChange={(event) => setForm((current) => ({ ...current, name: event.target.value }))} data-autofocus />
        </label>
        <div className="segmented" role="tablist" aria-label="Jenis nilai">
          <button type="button" role="tab" aria-selected={form.kind === 'percent'} className={form.kind === 'percent' ? 'active' : ''} onClick={() => setForm((current) => ({ ...current, kind: 'percent' }))}>Persentase</button>
          <button type="button" role="tab" aria-selected={form.kind === 'fixed'} className={form.kind === 'fixed' ? 'active' : ''} onClick={() => setForm((current) => ({ ...current, kind: 'fixed' }))}>Nominal tetap</button>
        </div>
        {form.kind === 'percent' ? (
          <label className="field">
            <span className="field-label">Persentase dari pemasukan</span>
            <span className="input-affix">
              <input className="input" inputMode="decimal" value={percent} placeholder="20" onChange={(event) => setPercent(event.target.value)} />
              <span>%</span>
            </span>
            <span className="hint">Disimpan sebagai basis poin agar pembulatan tetap eksak.</span>
          </label>
        ) : (
          <label className="field">
            <span className="field-label">Nominal tetap</span>
            <span className="input-affix">
              <span>Rp</span>
              <input className="input" inputMode="numeric" value={formatDigits(digitsOnly(fixed))} placeholder="500.000" onChange={(event) => setFixed(digitsOnly(event.target.value))} />
            </span>
          </label>
        )}
        <div className="field-grid">
          <label className="field">
            <span className="field-label">Akun tujuan</span>
            <select className="input" value={form.target_account_id} onChange={(event) => setForm((current) => ({ ...current, target_account_id: event.target.value }))}>
              <option value="">Pilih akun</option>
              {accounts.filter((account) => !account.archived).map((account) => (
                <option key={account.id} value={account.id}>{account.name}</option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">Prioritas</span>
            <input className="input" inputMode="numeric" value={form.priority} onChange={(event) => setForm((current) => ({ ...current, priority: digitsOnly(event.target.value) }))} />
          </label>
        </div>
        <label className="toggle-row">
          <span>
            <strong>Aktif</strong>
            <span className="tiny muted">Ikut dihitung saat preview dan apply.</span>
          </span>
          <input type="checkbox" role="switch" checked={form.active} onChange={(event) => setForm((current) => ({ ...current, active: event.target.checked }))} />
        </label>
      </form>
    </Modal>
  )
}

export default function Accounts() {
  const { push } = useToast()
  const confirm = useConfirm()
  const [accounts, setAccounts] = useState([])
  const [allocations, setAllocations] = useState([])
  const [month, setMonth] = useState(currentMonth())
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [showArchived, setShowArchived] = useState(false)
  const [accountModal, setAccountModal] = useState(null)
  const [transferOpen, setTransferOpen] = useState(false)
  const [transferFrom, setTransferFrom] = useState('')
  const [allocationModal, setAllocationModal] = useState(null)
  const [previewFrom, setPreviewFrom] = useState('')
  const [previewAmount, setPreviewAmount] = useState('')
  const [previewDate, setPreviewDate] = useState(todayISO())
  const [preview, setPreview] = useState(null)
  const [previewing, setPreviewing] = useState(false)
  const [applying, setApplying] = useState(false)

  const load = useCallback(async (signal) => {
    setLoading(true)
    setError('')
    try {
      const [accountList, allocationList] = await Promise.all([
        api.accounts.list(signal, month),
        api.allocations.list(signal),
      ])
      setAccounts(Array.isArray(accountList) ? accountList : [])
      setAllocations(Array.isArray(allocationList) ? allocationList : [])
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

  const activeAccounts = useMemo(() => accounts.filter((account) => !account.archived), [accounts])
  const archivedAccounts = useMemo(() => accounts.filter((account) => account.archived), [accounts])
  const totals = useMemo(() => {
    let income = 0
    let expense = 0
    for (const account of activeAccounts) {
      income += Number(account.month_income) || 0
      expense += Number(account.month_expense) || 0
    }
    return { income, expense, net: income - expense }
  }, [activeAccounts])

  useEffect(() => {
    if (!previewFrom && activeAccounts.length) setPreviewFrom(String(activeAccounts[0].id))
  }, [activeAccounts, previewFrom])

  useEffect(() => {
    setPreview(null)
  }, [previewFrom, previewAmount])

  const archiveAccount = async (account) => {
    const isArchived = Boolean(account.archived)
    const ok = await confirm({
      title: isArchived ? 'Aktifkan kembali akun?' : 'Arsipkan akun?',
      message: isArchived
        ? `${account.name} akan kembali tampil di daftar aktif.`
        : `${account.name} disembunyikan dari daftar aktif, tetapi transaksi historis tetap aman.`,
      confirmLabel: isArchived ? 'Aktifkan' : 'Arsipkan',
    })
    if (!ok) return
    try {
      await api.accounts.update(account.id, { archived: !isArchived })
      push(isArchived ? 'Akun diaktifkan kembali.' : 'Akun diarsipkan.')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const deleteAccount = async (account) => {
    const ok = await confirm({
      title: 'Hapus akun?',
      message: `Hapus ${account.name} permanen. Server akan menolak jika akun sudah memiliki transaksi; arsipkan sebagai gantinya.`,
      confirmLabel: 'Hapus',
      danger: true,
    })
    if (!ok) return
    try {
      await api.accounts.remove(account.id)
      push('Akun dihapus.')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const removeRule = async (rule) => {
    const ok = await confirm({
      title: 'Hapus aturan alokasi?',
      message: `${rule.name} tidak akan dipakai saat preview dan apply berikutnya.`,
      confirmLabel: 'Hapus',
      danger: true,
    })
    if (!ok) return
    try {
      await api.allocations.remove(rule.id)
      push('Aturan dihapus.')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const runPreview = async () => {
    const amount = digitsToAmount(digitsOnly(previewAmount))
    if (!previewFrom) return push('Pilih akun sumber.', 'error')
    if (amount <= 0) return push('Isi nominal pemasukan.', 'error')
    setPreviewing(true)
    try {
      const result = await api.allocations.preview({ amount, account_id: Number(previewFrom) })
      setPreview(result)
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setPreviewing(false)
    }
  }

  const applyAllocation = async () => {
    if (!preview) return
    setApplying(true)
    try {
      const result = await api.allocations.apply({
        amount: Number(preview.amount),
        account_id: Number(previewFrom),
        date: previewDate,
        rule_ids: preview.lines.map((line) => line.rule_id),
      })
      push(`${result?.transactions?.length ?? preview.lines.length} transfer alokasi dibuat.`)
      setPreview(null)
      setPreviewAmount('')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setApplying(false)
    }
  }

  const renderAccountCard = (account) => {
    const meta = accountMeta(account)
    const Icon = meta.icon
    return (
      <article className={`glass account-card${account.archived ? ' archived' : ''}`} key={account.id}>
        <div className="account-card-top">
          <span className="account-icon" style={{ '--accent': account.color || '#93c5fd' }}>
            <Icon size={20} />
          </span>
          <div className="account-title">
            <strong>{account.name}</strong>
            <span>{meta.label}{account.institution ? ` · ${account.institution}` : ''}</span>
          </div>
          <span className={`chip${account.archived ? ' muted' : ''}`}>{account.archived ? 'Arsip' : meta.label}</span>
        </div>
        <div className="account-flow">
          <div className="account-flow-row">
            <span>Masuk</span>
            <strong className="positive-text">{formatRupiah(account.month_income)}</strong>
          </div>
          <div className="account-flow-row">
            <span>Keluar</span>
            <strong className="expense-text">{formatRupiah(account.month_expense)}</strong>
          </div>
          <div className="account-flow-row account-flow-net">
            <span>Selisih</span>
            <Money value={account.month_net} tone={Number(account.month_net) < 0 ? 'negative' : 'positive'} />
          </div>
        </div>
        <div className="account-actions">
          {!account.archived ? (
            <button className="btn ghost xs" type="button" onClick={() => { setTransferFrom(account.id); setTransferOpen(true) }} title="Transfer dari akun">
              <ArrowLeftRight size={13} /> Transfer
            </button>
          ) : null}
          <button className="icon-button ghost" type="button" onClick={() => setAccountModal(account)} aria-label={`Ubah ${account.name}`} title="Ubah">
            <Pencil size={15} />
          </button>
          <button className="icon-button ghost" type="button" onClick={() => archiveAccount(account)} aria-label={account.archived ? `Aktifkan ${account.name}` : `Arsipkan ${account.name}`} title={account.archived ? 'Aktifkan' : 'Arsipkan'}>
            {account.archived ? <ArchiveRestore size={15} /> : <Archive size={15} />}
          </button>
          <button className="icon-button ghost danger-text" type="button" onClick={() => deleteAccount(account)} aria-label={`Hapus ${account.name}`} title="Hapus">
            <Trash2 size={15} />
          </button>
        </div>
      </article>
    )
  }

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Dompet"
        title="Akun & alokasi"
        subtitle={`Arus masuk dan keluar per akun · ${monthLabel(month)}`}
        actions={
          <>
            <label className="month-input-label glass">
              <span className="sr-only">Pilih bulan</span>
              <input type="month" className="month-input" value={month} max={currentMonth()} onChange={(event) => setMonth(event.target.value || currentMonth())} />
            </label>
            <button className="btn ghost" type="button" onClick={() => load()} disabled={loading}>
              <RefreshCw size={16} className={loading ? 'spin' : ''} />
            </button>
            <button className="btn primary" type="button" onClick={() => setAccountModal({})}>
              <Plus size={16} /> Akun
            </button>
          </>
        }
      />

      {error ? <ErrorState message={error} onRetry={() => load()} /> : null}

      <section className="account-summary-strip glass">
        <div><span className="tiny muted">Pemasukan bulan ini</span><strong className="positive-text">{formatRupiah(totals.income)}</strong></div>
        <div><span className="tiny muted">Pengeluaran bulan ini</span><strong className="expense-text">{formatRupiah(totals.expense)}</strong></div>
        <div><span className="tiny muted">Sisa bulan ini</span><strong>{formatRupiah(totals.net)}</strong></div>
        <div><span className="tiny muted">Akun aktif</span><strong>{activeAccounts.length}</strong></div>
        <div className="account-summary-actions">
          <button className="btn ghost sm" type="button" onClick={() => { setTransferFrom(''); setTransferOpen(true) }}>
            <ArrowLeftRight size={14} /> Transfer
          </button>
        </div>
      </section>

      {loading && !accounts.length ? (
        <div className="account-grid">
          {Array.from({ length: 3 }).map((_, index) => <SkeletonCard key={index} lines={4} />)}
        </div>
      ) : null}

      {!loading && !accounts.length ? (
        <div className="glass card">
          <EmptyState
            icon={WalletCards}
            title="Belum ada akun"
            message="Tambahkan bank, e-wallet, tunai, atau tabungan untuk mulai mencatat."
            action={<button className="btn primary sm" type="button" onClick={() => setAccountModal({})}><Plus size={15} /> Tambah akun</button>}
          />
        </div>
      ) : null}

      {activeAccounts.length ? (
        <div className="account-grid">{activeAccounts.map(renderAccountCard)}</div>
      ) : null}

      {archivedAccounts.length ? (
        <section className="glass card archived-card">
          <button className="archived-toggle" type="button" onClick={() => setShowArchived((value) => !value)} aria-expanded={showArchived}>
            <span><Archive size={16} /> Akun diarsipkan ({archivedAccounts.length})</span>
            <ChevronDown size={16} className={showArchived ? 'rotate' : ''} />
          </button>
          {showArchived ? <div className="account-grid archived-grid">{archivedAccounts.map(renderAccountCard)}</div> : null}
        </section>
      ) : null}

      <section className="glass card allocation-section">
        <div className="card-head">
          <div>
            <h2><Layers3 size={18} /> Aturan alokasi</h2>
            <p>Persentase memakai basis poin (1000 = 10%); nominal tetap dalam rupiah.</p>
          </div>
          <button className="btn ghost sm" type="button" onClick={() => setAllocationModal({})}>
            <Plus size={14} /> Aturan
          </button>
        </div>

        <div className="allocation-layout">
          <div className="allocation-rules">
            {allocations.length ? allocations.map((rule) => (
              <div className={`allocation-rule${rule.active === false ? ' inactive' : ''}`} key={rule.id}>
                <span className="rule-priority">{rule.priority ?? 0}</span>
                <span className="rule-copy">
                  <strong>{rule.name}</strong>
                  <span>
                    {rule.kind === 'percent'
                      ? `${(Number(rule.value) / 100).toLocaleString('id-ID', { maximumFractionDigits: 2 })}%`
                      : formatRupiah(rule.value)}
                    {' → '}{rule.target_account_name || accounts.find((account) => String(account.id) === String(rule.target_account_id))?.name || `Akun ${rule.target_account_id}`}
                  </span>
                </span>
                {rule.active === false ? <span className="chip muted">Nonaktif</span> : <span className="chip success">Aktif</span>}
                <div className="rule-actions">
                  <button className="icon-button ghost" type="button" onClick={() => setAllocationModal(rule)} aria-label={`Ubah ${rule.name}`}><Pencil size={14} /></button>
                  <button className="icon-button ghost danger-text" type="button" onClick={() => removeRule(rule)} aria-label={`Hapus ${rule.name}`}><Trash2 size={14} /></button>
                </div>
              </div>
            )) : (
              <EmptyState compact icon={Layers3} title="Belum ada aturan" message="Buat pembagian otomatis, misalnya 20% tabungan dan 10% darurat." />
            )}
          </div>

          <div className="allocation-preview">
            <h3>Preview & apply</h3>
            <div className="field-grid">
              <label className="field compact">
                <span className="field-label">Sumber dana</span>
                <select className="input" value={previewFrom} onChange={(event) => setPreviewFrom(event.target.value)}>
                  <option value="">Pilih akun</option>
                  {activeAccounts.map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}
                </select>
              </label>
              <label className="field compact">
                <span className="field-label">Nominal pemasukan</span>
                <span className="input-affix">
                  <span>Rp</span>
                  <input className="input" inputMode="numeric" value={formatDigits(digitsOnly(previewAmount))} onChange={(event) => setPreviewAmount(digitsOnly(event.target.value))} placeholder="0" />
                </span>
              </label>
            </div>
            <div className="preview-actions">
              <button className="btn ghost sm" type="button" onClick={runPreview} disabled={previewing || !allocations.length}>
                {previewing ? 'Menghitung…' : 'Preview'}
              </button>
              <label className="preview-date">
                <span className="sr-only">Tanggal apply</span>
                <input type="date" className="input sm" value={previewDate} onChange={(event) => setPreviewDate(event.target.value)} />
              </label>
            </div>

            {preview ? (
              <div className="preview-result">
                <div className="preview-lines">
                  {preview.lines.map((line) => (
                    <div className="preview-line" key={line.rule_id}>
                      <span>{line.name}</span>
                      <span className="tiny muted">{line.target_account_name}</span>
                      <strong>{formatRupiah(line.amount)}</strong>
                    </div>
                  ))}
                  <div className="preview-line unallocated">
                    <span>Tidak teralokasi</span>
                    <span />
                    <strong>{formatRupiah(preview.unallocated)}</strong>
                  </div>
                </div>
                <button className="btn primary block" type="button" onClick={applyAllocation} disabled={applying || !preview.lines.length}>
                  {applying ? 'Menerapkan…' : 'Terapkan alokasi'}
                </button>
                <p className="hint">Membuat {preview.lines.length} transfer pada {previewDate}. Bisa dihapus per transaksi jika keliru.</p>
              </div>
            ) : (
              <p className="hint preview-hint">Preview menghitung pembagian tanpa menyimpan. Terapkan hanya setelah angkanya cocok.</p>
            )}
          </div>
        </div>
      </section>

      <AccountForm open={Boolean(accountModal)} onClose={() => setAccountModal(null)} initial={accountModal?.id ? accountModal : null} onSaved={load} />
      <TransferForm open={transferOpen} onClose={() => { setTransferOpen(false); setTransferFrom('') }} accounts={accounts} onSaved={load} initialFromId={transferFrom} />
      <AllocationForm open={Boolean(allocationModal)} onClose={() => setAllocationModal(null)} initial={allocationModal?.id ? allocationModal : null} accounts={accounts} onSaved={load} />
    </div>
  )
}
