import { useEffect, useMemo, useReducer, useState } from 'react'
import { ArrowDownLeft, ArrowUpRight, ArrowLeftRight, Delete, Landmark, PiggyBank, Plus, Wallet } from 'lucide-react'
import Modal from './Modal.jsx'
import { api, errorMessage } from '../lib/api.js'
import { formatDigits, digitsToAmount, amountToDigits } from '../lib/money.js'
import { todayISO } from '../lib/dates.js'
import { initialQuickAdd, quickAddAmount, quickAddReducer } from '../lib/quickAdd.js'
import { categoryColor, categoryIcon } from '../lib/visuals.jsx'
import { useToast } from '../context/ToastContext.jsx'

const PRESETS = [5000, 10000, 20000, 50000, 100000]

const TYPE_TABS = [
  { value: 'expense', label: 'Keluar', icon: ArrowUpRight },
  { value: 'income', label: 'Masuk', icon: ArrowDownLeft },
  { value: 'transfer', label: 'Transfer', icon: ArrowLeftRight },
  { value: 'saving', label: 'Tabungan', icon: PiggyBank },
]

const KEYPAD = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '000', '0', 'back']

function categoryKindForType(type) {
  if (type === 'income') return 'income'
  if (type === 'saving') return 'saving'
  if (type === 'transfer') return null
  return 'expense'
}

export default function TransactionSheet({
  open,
  onClose,
  onSaved,
  accounts = [],
  categories = [],
  initial = null,
  defaultDate,
  defaultType = 'expense',
  defaultAccountId = '',
}) {
  const { push } = useToast()
  const [state, dispatch] = useReducer(quickAddReducer, undefined, () => initialQuickAdd())
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [showMerchant, setShowMerchant] = useState(false)
  const [merchant, setMerchant] = useState('')

  useEffect(() => {
    if (!open) return
    setError('')
    setSaving(false)
    if (initial) {
      dispatch({
        type: 'reset',
        overrides: {
          type: initial.type || 'expense',
          digits: amountToDigits(initial.amount),
          date: initial.date || todayISO(),
          categoryId: initial.category_id || initial.category?.id || '',
          accountId: initial.account_id || initial.account?.id || '',
          toAccountId: initial.to_account_id || initial.to_account?.id || '',
          note: initial.note || '',
        },
      })
      setMerchant(initial.merchant || '')
      setShowMerchant(Boolean(initial.merchant))
    } else {
      dispatch({
        type: 'reset',
        overrides: {
          type: defaultType,
          date: defaultDate || todayISO(),
          accountId:
            defaultAccountId ||
            accounts.find((account) => !account.archived && account.type !== 'credit')?.id ||
            accounts[0]?.id ||
            '',
        },
      })
      setMerchant('')
      setShowMerchant(false)
    }
  }, [open, initial, defaultDate, defaultType, defaultAccountId])

  useEffect(() => {
    if (!open || initial || state.accountId || !accounts.length) return
    const preferred =
      (defaultAccountId && accounts.find((account) => String(account.id) === String(defaultAccountId))) ||
      accounts.find((account) => !account.archived && account.type !== 'credit') ||
      accounts[0]
    if (preferred?.id) dispatch({ type: 'set', field: 'accountId', value: preferred.id })
  }, [open, initial, accounts, state.accountId, defaultAccountId])

  const kind = categoryKindForType(state.type)
  const visibleCategories = useMemo(() => {
    if (!kind) return []
    return categories.filter((category) => !category.archived && category.kind === kind)
  }, [categories, kind])

  const activeAccounts = useMemo(() => {
    const list = accounts.filter((account) => !account.archived && account.type !== 'credit')
    if (state.accountId && !list.some((account) => String(account.id) === String(state.accountId))) {
      const current = accounts.find((account) => String(account.id) === String(state.accountId))
      if (current) return [...list, current]
    }
    return list
  }, [accounts, state.accountId])
  const targetAccounts = useMemo(
    () => accounts.filter((account) => !account.archived && String(account.id) !== String(state.accountId)),
    [accounts, state.accountId],
  )
  const amount = quickAddAmount(state)
  const canSave =
    amount > 0 &&
    Boolean(state.accountId) &&
    Boolean(state.date) &&
    (state.type === 'transfer'
      ? Boolean(state.toAccountId) && String(state.toAccountId) !== String(state.accountId)
      : state.type === 'saving'
        ? Boolean(state.toAccountId)
        : state.type === 'income'
          ? true
          : Boolean(state.categoryId))
  const selectedAccount = activeAccounts.find((account) => String(account.id) === String(state.accountId))

  const typeOptions = useMemo(() => {
    if (initial?.type && !TYPE_TABS.some((tab) => tab.value === initial.type)) {
      return [...TYPE_TABS, { value: initial.type, label: 'Tagihan', icon: Wallet }]
    }
    return TYPE_TABS
  }, [initial])

  const handleKey = (key) => {
    if (key === 'back') dispatch({ type: 'backspace' })
    else dispatch({ type: 'appendDigit', value: key })
  }

  const save = async (addAnother = false) => {
    if (!canSave || saving) {
      if (amount <= 0) setError('Isi nominal lebih dari nol.')
      else if (!state.accountId) setError('Pilih akun sumber.')
      else if (state.type === 'transfer' && !state.toAccountId) setError('Pilih akun tujuan transfer.')
      else if (state.type === 'saving' && !state.toAccountId) setError('Pilih akun tabungan tujuan.')
      else if (!state.categoryId && state.type === 'expense') setError('Pilih kategori.')
      return
    }
    setSaving(true)
    setError('')
    const payload = {
      type: state.type,
      date: state.date,
      amount,
      account_id: Number(state.accountId),
      to_account_id:
        state.type === 'transfer' || state.type === 'saving' ? Number(state.toAccountId) : null,
      category_id:
        state.type === 'transfer' || state.type === 'saving' || state.type === 'income'
          ? null
          : Number(state.categoryId),
      note: state.note.trim(),
      merchant: merchant.trim(),
    }
    try {
      const result = initial?.id
        ? await api.transactions.update(initial.id, payload)
        : await api.transactions.create(payload)
      push(initial?.id ? 'Transaksi diperbarui.' : 'Transaksi tersimpan.')
      onSaved?.(result?.transaction || result, { edit: Boolean(initial?.id) })
      if (addAnother && !initial?.id) {
        dispatch({
          type: 'reset',
          overrides: {
            type: state.type,
            date: state.date,
            accountId: state.accountId,
            toAccountId: state.toAccountId,
            categoryId: state.categoryId,
          },
        })
        setMerchant('')
      } else {
        onClose?.()
      }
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
      title={initial?.id ? 'Ubah transaksi' : 'Catat cepat'}
      description={initial?.id ? 'Perbarui detail transaksi ini.' : 'Angka, kategori, simpan. Selesai.'}
      size="lg"
      variant="sheet"
      footer={
        <div className="tx-sheet-foot">
          {error ? <span className="form-error" role="alert">{error}</span> : null}
          <div className="tx-sheet-actions">
            {!initial?.id ? (
              <button className="btn ghost" type="button" disabled={saving} onClick={() => save(true)}>
                <Plus size={16} /> Simpan & tambah
              </button>
            ) : null}
            <button className="btn primary" type="button" disabled={saving || !canSave} onClick={() => save(false)}>
              {saving ? 'Menyimpan…' : initial?.id ? 'Simpan perubahan' : 'Simpan transaksi'}
            </button>
          </div>
        </div>
      }
    >
      <div className="tx-sheet">
        <section className="tx-amount-pane">
          <div className="segmented tx-type-tabs" role="tablist" aria-label="Jenis transaksi">
            {typeOptions.map((tab) => (
              <button
                key={tab.value}
                type="button"
                role="tab"
                aria-selected={state.type === tab.value}
                className={state.type === tab.value ? 'active' : ''}
                onClick={() => dispatch({ type: 'setType', value: tab.value })}
              >
                <tab.icon size={15} /> {tab.label}
              </button>
            ))}
          </div>

          <div className={`amount-display amount-${state.type}`}>
            {state.type === 'expense' || state.type === 'income' ? (
              <button
                type="button"
                className={`amount-sign${state.type === 'income' ? ' in' : ' out'}`}
                aria-label={state.type === 'income' ? 'Ubah menjadi pengeluaran' : 'Ubah menjadi pemasukan'}
                aria-pressed={state.type === 'income'}
                onClick={() =>
                  dispatch({ type: 'setType', value: state.type === 'income' ? 'expense' : 'income' })
                }
              >
                {state.type === 'income' ? '+' : '−'}
              </button>
            ) : null}
            <span className="amount-currency">Rp</span>
            <label className="sr-only" htmlFor="tx-amount-input">Nominal</label>
            <input
              id="tx-amount-input"
              inputMode="numeric"
              autoComplete="off"
              data-autofocus
              value={formatDigits(state.digits)}
              placeholder="0"
              onChange={(event) => dispatch({ type: 'setDigits', value: event.target.value })}
              onFocus={(event) => event.currentTarget.select()}
            />
          </div>

          <div className="amount-presets" aria-label="Nominal cepat">
            {PRESETS.map((preset) => (
              <button key={preset} type="button" onClick={() => dispatch({ type: 'preset', value: preset })}>
                +{preset / 1000}rb
              </button>
            ))}
            <button type="button" onClick={() => dispatch({ type: 'clear' })} className="preset-clear">
              Reset
            </button>
          </div>

          <div className="keypad" aria-label="Keypad nominal">
            {KEYPAD.map((key) => (
              <button
                key={key}
                type="button"
                className={key === 'back' ? 'key-back' : ''}
                onClick={() => handleKey(key)}
                aria-label={key === 'back' ? 'Hapus angka' : key}
              >
                {key === 'back' ? <Delete size={19} /> : key}
              </button>
            ))}
          </div>
        </section>

        <section className="tx-detail-pane">
          {state.type === 'income' ? (
            <div className="field income-category-note">
              <span className="field-label">Kategori otomatis</span>
              <strong>{selectedAccount?.name || 'Pilih akun pemasukan'}</strong>
              <span className="tiny muted">Pemasukan langsung tercatat atas nama akun yang menerima.</span>
            </div>
          ) : state.type !== 'transfer' && state.type !== 'saving' ? (
            <div className="field">
              <div className="field-label-row">
                <span className="field-label">Kategori</span>
                <span className="muted tiny">{visibleCategories.length} pilihan</span>
              </div>
              {visibleCategories.length ? (
                <div className="chip-grid" role="listbox" aria-label="Pilih kategori">
                  {visibleCategories.map((category) => {
                    const Icon = categoryIcon(category)
                    const active = String(state.categoryId) === String(category.id)
                    return (
                      <button
                        key={category.id}
                        type="button"
                        role="option"
                        aria-selected={active}
                        className={`category-chip${active ? ' active' : ''}`}
                        style={{ '--chip-color': categoryColor(category) }}
                        onClick={() => dispatch({ type: 'set', field: 'categoryId', value: category.id })}
                      >
                        <span className="category-chip-icon">
                          <Icon size={14} />
                        </span>
                        <span>{category.name}</span>
                      </button>
                    )
                  })}
                </div>
              ) : (
                <p className="hint">Belum ada kategori untuk jenis ini. Tambahkan di Pengaturan.</p>
              )}
            </div>
          ) : (
            <div className="field">
              <span className="field-label">Tujuan</span>
              <select
                className="input"
                value={state.toAccountId}
                onChange={(event) => dispatch({ type: 'set', field: 'toAccountId', value: event.target.value })}
                aria-label="Akun tujuan"
              >
                <option value="">Pilih akun tujuan</option>
                {targetAccounts.map((account) => (
                  <option key={account.id} value={account.id}>
                    {account.name} · {account.type}
                  </option>
                ))}
              </select>
            </div>
          )}

          <div className="field-grid">
            <div className="field">
              <label className="field-label" htmlFor="tx-account">Dari akun</label>
              <select
                id="tx-account"
                className="input"
                value={state.accountId}
                onChange={(event) => dispatch({ type: 'set', field: 'accountId', value: event.target.value })}
              >
                <option value="">Pilih akun</option>
                {activeAccounts.map((account) => (
                  <option key={account.id} value={account.id}>
                    {account.name}
                  </option>
                ))}
              </select>
            </div>
            <div className="field">
              <label className="field-label" htmlFor="tx-date">Tanggal</label>
              <input
                id="tx-date"
                type="date"
                className="input"
                value={state.date}
                max={todayISO()}
                onChange={(event) => dispatch({ type: 'set', field: 'date', value: event.target.value })}
              />
            </div>
          </div>

          <div className="field">
            <label className="field-label" htmlFor="tx-note">Catatan</label>
            <textarea
              id="tx-note"
              className="input"
              rows={2}
              maxLength={280}
              placeholder="mis. makan siang, bensin, gaji November"
              value={state.note}
              onChange={(event) => dispatch({ type: 'set', field: 'note', value: event.target.value })}
            />
          </div>

          {showMerchant ? (
            <div className="field">
              <label className="field-label" htmlFor="tx-merchant">Merchant</label>
              <input
                id="tx-merchant"
                className="input"
                maxLength={120}
                value={merchant}
                onChange={(event) => setMerchant(event.target.value)}
              />
            </div>
          ) : (
            <button className="link-button" type="button" onClick={() => setShowMerchant(true)}>
              <Plus size={14} /> Tambah merchant
            </button>
          )}

          <div className="tx-summary-strip">
            <span>
              <Landmark size={14} />{' '}
              {activeAccounts.find((account) => String(account.id) === String(state.accountId))?.name || 'Pilih akun'}
            </span>
            <span>
              {kind ? `${visibleCategories.filter((item) => String(item.id) === String(state.categoryId)).length ? '1' : '0'} kategori` : 'Transfer'}
            </span>
            <span className="mono">{state.date}</span>
          </div>
        </section>
      </div>
    </Modal>
  )
}
