import { useEffect, useState } from 'react'
import { CalendarDays, Landmark } from 'lucide-react'
import Modal from './Modal.jsx'
import { api, errorMessage } from '../lib/api.js'
import { formatRupiah, digitsOnly, digitsToAmount, formatDigits } from '../lib/money.js'
import { todayISO, monthLabel } from '../lib/dates.js'
import { useToast } from '../context/ToastContext.jsx'

export default function BillPayModal({ open, onClose, bill, month, accounts = [], onPaid }) {
  const { push } = useToast()
  const [amount, setAmount] = useState('')
  const [date, setDate] = useState(todayISO())
  const [accountId, setAccountId] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!open) return
    setAmount(String(bill?.amount || ''))
    setDate(todayISO())
    setError('')
    setSaving(false)
    const preferred = bill?.account_id || bill?.account?.id
    const valid = accounts.find((account) => String(account.id) === String(preferred) && !account.archived)
    setAccountId(valid?.id || accounts.find((account) => !account.archived && account.type !== 'credit')?.id || '')
  }, [open, bill, accounts])

  const submit = async (event) => {
    event.preventDefault()
    const value = digitsToAmount(digitsOnly(amount))
    if (value <= 0) {
      setError('Nominal harus lebih dari nol.')
      return
    }
    if (!accountId) {
      setError('Pilih akun pembayaran.')
      return
    }
    setSaving(true)
    setError('')
    try {
      await api.bills.pay(bill.id, {
        month,
        date,
        account_id: Number(accountId),
        amount: value,
      })
      push(`${bill.name} ditandai lunas untuk ${monthLabel(month)}.`)
      onPaid?.()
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
      title={bill ? `Bayar ${bill.name}` : 'Bayar tagihan'}
      description={month ? `Periode ${monthLabel(month)}` : ''}
      size="sm"
      footer={
        <>
          <button className="btn ghost" type="button" onClick={onClose}>Batal</button>
          <button className="btn primary" type="submit" form="bill-pay-form" disabled={saving}>
            {saving ? 'Memproses…' : 'Bayar tagihan'}
          </button>
        </>
      }
    >
      <form className="stack-form" onSubmit={submit} id="bill-pay-form">
        <div className="pay-summary">
          <span className="pay-icon"><Landmark size={18} /></span>
          <div>
            <strong>{bill?.name}</strong>
            <span>Tagihan {monthLabel(month)} · jatuh tempo hari {bill?.due_day || 1}</span>
          </div>
          <span className="pay-amount">{formatRupiah(bill?.amount)}</span>
        </div>
        {error ? <div className="form-error" role="alert">{error}</div> : null}
        <label className="field">
          <span className="field-label">Nominal dibayar</span>
          <span className="input-affix">
            <span>Rp</span>
            <input
              className="input"
              inputMode="numeric"
              value={formatDigits(digitsOnly(amount))}
              onChange={(event) => setAmount(digitsOnly(event.target.value))}
              data-autofocus
            />
          </span>
        </label>
        <div className="field-grid">
          <label className="field">
            <span className="field-label">Tanggal bayar</span>
            <span className="input-affix">
              <CalendarDays size={15} />
              <input type="date" className="input" value={date} onChange={(event) => setDate(event.target.value)} />
            </span>
          </label>
          <label className="field">
            <span className="field-label">Akun</span>
            <select className="input" value={accountId} onChange={(event) => setAccountId(event.target.value)}>
              <option value="">Pilih akun</option>
              {accounts.filter((account) => !account.archived).map((account) => (
                <option key={account.id} value={account.id}>{account.name}</option>
              ))}
            </select>
          </label>
        </div>
        <p className="hint">Membayar tagihan membuat transaksi dan menandai periode ini lunas. Bisa dibatalkan dari halaman Tagihan.</p>
      </form>
    </Modal>
  )
}
