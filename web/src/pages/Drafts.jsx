import { useCallback, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import {
  CheckCheck,
  FileImage,
  FileText,
  Inbox,
  Link2,
  Loader2,
  RotateCcw,
  ShieldCheck,
  Sparkles,
  Upload,
  X,
} from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import Money from '../components/Money.jsx'
import Modal from '../components/Modal.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { SkeletonRows } from '../components/Skeleton.jsx'
import { useConfirm } from '../context/ConfirmContext.jsx'
import { useToast } from '../context/ToastContext.jsx'
import { api, errorMessage } from '../lib/api.js'
import { formatRupiah, digitsOnly, digitsToAmount, formatDigits, amountToDigits } from '../lib/money.js'
import { formatTimestamp, todayISO } from '../lib/dates.js'

const STATUS_TABS = [
  { value: 'pending', label: 'Menunggu' },
  { value: 'approved', label: 'Disetujui' },
  { value: 'rejected', label: 'Ditolak' },
  { value: 'rolled_back', label: 'Dibatalkan' },
]

const SOURCE_LABEL = {
  telegram: 'Telegram',
  bot: 'Telegram',
  web: 'Web',
  upload: 'Unggahan',
  ocr: 'OCR',
  manual: 'Manual',
}

function confidencePct(value) {
  const n = Number(value)
  if (!Number.isFinite(n)) return null
  return Math.round(n <= 1 ? n * 100 : n)
}

function ConfidenceBadge({ value, label = 'Keyakinan' }) {
  const pct = confidencePct(value)
  if (pct === null) return null
  const tone = pct >= 85 ? 'good' : pct >= 60 ? 'warn' : 'low'
  return (
    <span className={`confidence confidence-${tone}`} title={`${label}: ${pct}%`}>
      <ShieldCheck size={12} /> {pct}%
    </span>
  )
}

function AttachmentPreview({ attachment }) {
  if (!attachment) return null
  const mime = attachment.mime || ''
  const url = attachment.url || (attachment.id ? `/uploads/${attachment.id}` : '')
  const isImage = mime.startsWith('image/') || /\.(png|jpe?g|webp|heic)$/i.test(attachment.original_name || url)
  if (!url) return null
  if (isImage) {
    return (
      <a className="draft-attachment" href={url} target="_blank" rel="noreferrer" aria-label={`Buka lampiran ${attachment.original_name || ''}`}>
        <img src={url} alt={attachment.original_name || 'Lampiran draft'} loading="lazy" />
        <span className="draft-attachment-label"><FileImage size={13} /> {attachment.original_name || 'Gambar'}</span>
      </a>
    )
  }
  return (
    <a className="draft-attachment-file" href={url} target="_blank" rel="noreferrer">
      <FileText size={20} />
      <span>
        <strong>{attachment.original_name || 'Lampiran'}</strong>
        <span className="tiny muted">{mime || 'Buka file'}</span>
      </span>
    </a>
  )
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const node = document.createElement('textarea')
    node.value = text
    node.style.position = 'fixed'
    node.style.opacity = '0'
    document.body.appendChild(node)
    node.select()
    const ok = document.execCommand('copy')
    node.remove()
    return ok
  }
}

function nextLocalRow(row) {
  return {
    ...row,
    description: row.description,
    amount: Number(row.amount) || 0,
    date: row.date || todayISO(),
    direction: row.direction || 'out',
    category_id: row.category_id || row.category?.id || '',
    account_id: row.account_id || '',
    selected: row.selected !== false,
  }
}

export default function Drafts() {
  const { push } = useToast()
  const confirm = useConfirm()
  const [searchParams] = useSearchParams()
  const focusId = Number(searchParams.get('focus')) || null
  const [status, setStatus] = useState('pending')
  const [drafts, setDrafts] = useState([])
  const [categories, setCategories] = useState([])
  const [accounts, setAccounts] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [dirty, setDirty] = useState(() => new Set())
  const [busy, setBusy] = useState('')
  const [uploading, setUploading] = useState(false)
  const [preview, setPreview] = useState(null)
  const fileRef = useRef(null)

  const load = useCallback(async (signal) => {
    setLoading(true)
    setError('')
    try {
      const [list, categoryList, accountList] = await Promise.all([
        api.drafts.list(status, signal),
        api.categories.list(undefined, signal),
        api.accounts.list(signal),
      ])
      const raw = Array.isArray(list) ? list : []
      const enriched = await Promise.all(raw.map(async (draft) => {
        if (Array.isArray(draft.rows)) return draft
        try {
          const detail = await api.drafts.get(draft.id)
          return { ...draft, ...(detail?.draft || {}) }
        } catch {
          return { ...draft, rows: [] }
        }
      }))
      const activeAccounts = Array.isArray(accountList) ? accountList.filter((account) => !account.archived) : []
      setDrafts(enriched.map((draft) => {
        const rows = (draft.rows || []).slice().sort((a, b) => (a.sort_order ?? a.id) - (b.sort_order ?? b.id)).map(nextLocalRow)
        const rowAccount = rows.find((row) => row.account_id)?.account_id
        return {
          ...draft,
          account_id: draft.account_id || rowAccount || '',
          rows,
        }
      }))
      setCategories(Array.isArray(categoryList) ? categoryList.filter((category) => !category.archived) : [])
      setAccounts(activeAccounts)
      setDirty(new Set())
    } catch (err) {
      if (err?.name === 'AbortError') return
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [status])

  useEffect(() => {
    const controller = new AbortController()
    load(controller.signal)
    return () => controller.abort()
  }, [load])

  useEffect(() => {
    if (!focusId || loading) return
    const node = document.getElementById(`draft-${focusId}`)
    if (node) {
      node.scrollIntoView({ behavior: 'smooth', block: 'center' })
    }
  }, [focusId, loading, drafts])

  const updateRow = (draftId, rowId, patch) => {
    setDrafts((current) => current.map((draft) => {
      if (draft.id !== draftId) return draft
      return { ...draft, rows: draft.rows.map((row) => (row.id === rowId ? { ...row, ...patch } : row)) }
    }))
    setDirty((current) => {
      const next = new Set(current)
      next.add(draftId)
      return next
    })
  }

  const setDraftAccount = (draftId, accountId) => {
    setDrafts((current) => current.map((draft) => {
      if (draft.id !== draftId) return draft
      return {
        ...draft,
        account_id: accountId,
        rows: draft.rows.map((row) => ({ ...row, account_id: accountId })),
      }
    }))
    setDirty((current) => {
      const next = new Set(current)
      next.add(draftId)
      return next
    })
  }

  const saveRows = async (draft, silent = false) => {
    const payload = {
      rows: draft.rows.map((row) => ({
        id: row.id,
        date: row.date,
        amount: Number(row.amount) || 0,
        direction: row.direction,
        category_id: row.category_id ? Number(row.category_id) : null,
        account_id: row.account_id ? Number(row.account_id) : null,
        description: row.description,
        selected: Boolean(row.selected),
      })),
    }
    await api.drafts.update(draft.id, payload)
    setDirty((current) => {
      const next = new Set(current)
      next.delete(draft.id)
      return next
    })
    if (!silent) push('Perubahan baris disimpan.')
  }

  const approve = async (draft) => {
    const chosen = draft.rows.filter((row) => row.selected)
    if (!chosen.length) return push('Pilih minimal satu baris.', 'error')
    const invalid = chosen.find((row) => !(Number(row.amount) > 0) || !row.date || !row.category_id)
    if (invalid) return push('Setiap baris terpilih harus memiliki nominal, tanggal, dan kategori.', 'error')
    if (!draft.account_id) return push('Pilih sumber dana sebelum menyetujui draft.', 'error')
    const total = chosen.reduce((sum, row) => sum + (Number(row.amount) || 0), 0)
    const ok = await confirm({
      title: `Setujui ${chosen.length} baris?`,
      message: `Total ${formatRupiah(total)} akan dibuat sebagai transaksi dalam satu batch. Kamu masih bisa rollback setelahnya.`,
      confirmLabel: 'Setujui & buat transaksi',
    })
    if (!ok) return
    setBusy(`approve-${draft.id}`)
    try {
      if (dirty.has(draft.id)) await saveRows(draft, true)
      const result = await api.drafts.approve(draft.id, {
        row_ids: chosen.map((row) => row.id),
        account_id: Number(draft.account_id),
      })
      push(`${result?.transactions?.length ?? chosen.length} transaksi dibuat dari draft.`)
      await load()
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setBusy('')
    }
  }

  const reject = async (draft) => {
    const ok = await confirm({
      title: 'Tolak draft?',
      message: 'Draft ditandai ditolak dan tidak membuat transaksi apa pun.',
      confirmLabel: 'Tolak draft',
      danger: true,
    })
    if (!ok) return
    setBusy(`reject-${draft.id}`)
    try {
      await api.drafts.reject(draft.id)
      push('Draft ditolak.')
      await load()
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setBusy('')
    }
  }

  const rollback = async (draft) => {
    const ok = await confirm({
      title: 'Rollback batch?',
      message: 'Semua transaksi dari batch draft ini akan dihapus. Transaksi yang diedit manual setelah approval tidak akan disentuh server.',
      confirmLabel: 'Rollback',
      danger: true,
    })
    if (!ok) return
    setBusy(`rollback-${draft.id}`)
    try {
      await api.drafts.rollback(draft.id)
      push('Batch draft di-rollback.')
      await load()
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setBusy('')
    }
  }

  const uploadFile = async (file) => {
    if (!file) return
    if (file.size > 10 * 1024 * 1024) return push('Ukuran file maksimal 10 MB.', 'error')
    setUploading(true)
    try {
      await api.drafts.upload(file)
      push('Draft baru diproses. Tinjau hasilnya di bawah.', 'success')
      setStatus('pending')
      await load()
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setUploading(false)
      if (fileRef.current) fileRef.current.value = ''
    }
  }

  const copyLink = async (draft) => {
    const url = `${window.location.origin}/drafts?focus=${draft.id}`
    const ok = await copyText(url)
    push(ok ? 'Tautan draft disalin.' : 'Gagal menyalin tautan.', ok ? 'success' : 'error', url)
  }

  const toggleRow = (draft, row, checked) => updateRow(draft.id, row.id, { selected: checked })
  const toggleAll = (draft, checked) => {
    for (const row of draft.rows) updateRow(draft.id, row.id, { selected: checked })
  }

  const selectedTotal = (draft) => draft.rows
    .filter((row) => row.selected)
    .reduce((sum, row) => sum + (Number(row.amount) || 0), 0)

  const categoryOptions = (direction) => {
    const kind = direction === 'in' ? 'income' : 'expense'
    const filtered = categories.filter((category) => category.kind === kind)
    return filtered.length ? filtered : categories
  }

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Validasi otomatis"
        title="Draft review"
        subtitle="Hasil OCR, LLM, dan Telegram tidak pernah masuk otomatis. Periksa, ubah, lalu setujui."
        actions={
          <>
            <input
              ref={fileRef}
              type="file"
              accept="image/jpeg,image/png,image/webp,image/heic,application/pdf"
              className="sr-only"
              id="draft-upload"
              onChange={(event) => uploadFile(event.target.files?.[0])}
            />
            <button className="btn ghost" type="button" onClick={() => fileRef.current?.click()} disabled={uploading}>
              {uploading ? <Loader2 size={16} className="spin" /> : <Upload size={16} />} {uploading ? 'Memproses…' : 'Unggah'}
            </button>
            <button className="btn ghost" type="button" onClick={() => load()} disabled={loading}>
              <RotateCcw size={16} className={loading ? 'spin' : ''} />
            </button>
          </>
        }
      />

      <div className="draft-tabs" role="tablist" aria-label="Status draft">
        {STATUS_TABS.map((tab) => (
          <button
            key={tab.value}
            type="button"
            role="tab"
            aria-selected={status === tab.value}
            className={status === tab.value ? 'active' : ''}
            onClick={() => setStatus(tab.value)}
          >
            {tab.label}
            {status === tab.value && drafts.length ? <span className="tab-count">{drafts.length}</span> : null}
          </button>
        ))}
        <span className="draft-tabs-hint"><Sparkles size={13} /> Tidak ada auto-approve</span>
      </div>

      {error ? <ErrorState message={error} onRetry={() => load()} /> : null}

      {loading && !drafts.length ? (
        <div className="glass card"><SkeletonRows rows={7} /></div>
      ) : null}

      {!loading && !drafts.length && !error ? (
        <div className="glass card">
          <EmptyState
            icon={status === 'pending' ? Inbox : ShieldCheck}
            title={status === 'pending' ? 'Inbox bersih' : `Tidak ada draft ${STATUS_TABS.find((tab) => tab.value === status)?.label.toLowerCase()}`}
            message={status === 'pending' ? 'Kirim teks atau screenshot mutasi lewat Telegram, atau unggah gambar di sini.' : 'Draft dengan status ini akan muncul di sini.'}
            action={status === 'pending' ? (
              <button className="btn primary sm" type="button" onClick={() => fileRef.current?.click()}>
                <Upload size={15} /> Unggah screenshot
              </button>
            ) : null}
          />
        </div>
      ) : null}

      <div className="draft-list">
        {drafts.map((draft) => {
          const selectedRows = draft.rows.filter((row) => row.selected)
          const selectedCount = selectedRows.length
          const canEdit = draft.status === 'pending'
          const draftBusy = busy.endsWith(`-${draft.id}`)
          const rowCategory = draft.rows[0]?.category
          return (
            <article
              key={draft.id}
              id={`draft-${draft.id}`}
              className={`glass draft-card${focusId === draft.id ? ' focused' : ''}`}
            >
              <header className="draft-head">
                <div className="draft-head-main">
                  <span className={`draft-source source-${draft.source || 'web'}`}>
                    {SOURCE_LABEL[draft.source] || draft.source || 'Draft'}
                  </span>
                  <div className="draft-title">
                    <strong>Draft #{draft.id}</strong>
                    <span>{formatTimestamp(draft.created_at)}</span>
                  </div>
                  <ConfidenceBadge value={draft.confidence} />
                  <span className={`status-pill status-${draft.status}`}>{STATUS_TABS.find((tab) => tab.value === draft.status)?.label || draft.status}</span>
                  {draft.batch_id ? <span className="chip muted">Batch {draft.batch_id}</span> : null}
                </div>
                <div className="draft-head-actions">
                  <button className="icon-button ghost" type="button" onClick={() => copyLink(draft)} aria-label="Salin tautan draft" title="Salin tautan web">
                    <Link2 size={15} />
                  </button>
                  {draft.attachment ? (
                    <button className="icon-button ghost" type="button" onClick={() => setPreview(draft.attachment)} aria-label="Perbesar lampiran" title="Lihat lampiran">
                      <FileImage size={15} />
                    </button>
                  ) : null}
                </div>
              </header>

              <div className="draft-body">
                <div className="draft-context">
                  <AttachmentPreview attachment={draft.attachment} />
                  {draft.raw_text ? (
                    <blockquote className="draft-raw">
                      <span className="tiny muted">Teks sumber</span>
                      {draft.raw_text}
                    </blockquote>
                  ) : null}
                  {draft.approved_at ? (
                    <span className="tiny muted">Disetujui {formatTimestamp(draft.approved_at)}</span>
                  ) : null}
                  <label className="draft-account-field">
                    <span className="field-label">Sumber dana</span>
                    <select
                      className="input sm"
                      value={draft.account_id || ''}
                      onChange={(event) => setDraftAccount(draft.id, event.target.value)}
                      disabled={!canEdit}
                    >
                      <option value="">Pilih akun</option>
                      {accounts.map((account) => (
                        <option key={account.id} value={account.id}>{account.name}{account.institution ? ` · ${account.institution}` : ''}</option>
                      ))}
                    </select>
                  </label>
                  <div className="draft-context-meta">
                    <span>{draft.rows.length} baris</span>
                    {rowCategory ? <span>Kategori awal: {rowCategory.name}</span> : null}
                    {draft.attachment?.original_name ? <span>{draft.attachment.original_name}</span> : null}
                  </div>
                </div>

                <div className="draft-rows-wrap">
                  <div className="draft-rows-head">
                    <label className="checkbox-wrap">
                      <input
                        type="checkbox"
                        checked={draft.rows.length > 0 && draft.rows.every((row) => row.selected)}
                        onChange={(event) => toggleAll(draft, event.target.checked)}
                        disabled={!canEdit}
                        aria-label="Pilih semua baris"
                      />
                      <span className="checkbox-mark" aria-hidden="true" />
                    </label>
                    <span>Baris</span>
                    <span className="draft-col-date">Tanggal</span>
                    <span className="draft-col-desc">Deskripsi</span>
                    <span className="draft-col-dir">Arah</span>
                    <span className="draft-col-cat">Kategori</span>
                    <span className="draft-col-amount">Nominal</span>
                    <span className="draft-col-conf">AI</span>
                  </div>

                  <div className="draft-rows">
                    {draft.rows.map((row) => (
                      <div className={`draft-row${row.selected ? ' selected' : ''}`} key={row.id}>
                        <label className="checkbox-wrap">
                          <input
                            type="checkbox"
                            checked={Boolean(row.selected)}
                            onChange={(event) => toggleRow(draft, row, event.target.checked)}
                            disabled={!canEdit}
                            aria-label={`Pilih baris ${row.description || row.id}`}
                          />
                          <span className="checkbox-mark" aria-hidden="true" />
                        </label>
                        <span className="draft-row-id">#{row.id}</span>
                        <label className="draft-cell draft-col-date">
                          <span className="sr-only">Tanggal baris {row.id}</span>
                          <input type="date" className="input sm" value={row.date || ''} disabled={!canEdit} onChange={(event) => updateRow(draft.id, row.id, { date: event.target.value })} />
                        </label>
                        <label className="draft-cell draft-col-desc">
                          <span className="sr-only">Deskripsi baris {row.id}</span>
                          <input className="input sm" value={row.description || ''} maxLength={160} disabled={!canEdit} onChange={(event) => updateRow(draft.id, row.id, { description: event.target.value })} />
                        </label>
                        <label className="draft-cell draft-col-dir">
                          <span className="sr-only">Arah baris {row.id}</span>
                          <select className="input sm" value={row.direction || 'out'} disabled={!canEdit} onChange={(event) => updateRow(draft.id, row.id, { direction: event.target.value, category_id: '' })}>
                            <option value="out">Keluar</option>
                            <option value="in">Masuk</option>
                          </select>
                        </label>
                        <label className="draft-cell draft-col-cat">
                          <span className="sr-only">Kategori baris {row.id}</span>
                          <select className="input sm" value={row.category_id || ''} disabled={!canEdit} onChange={(event) => updateRow(draft.id, row.id, { category_id: event.target.value })}>
                            <option value="">Pilih</option>
                            {categoryOptions(row.direction).map((category) => (
                              <option key={category.id} value={category.id}>{category.name}</option>
                            ))}
                          </select>
                        </label>
                        <label className="draft-cell draft-col-amount">
                          <span className="sr-only">Nominal baris {row.id}</span>
                          <span className="input-affix compact">
                            <span>Rp</span>
                            <input
                              className="input sm"
                              inputMode="numeric"
                              value={formatDigits(amountToDigits(row.amount))}
                              disabled={!canEdit}
                              onChange={(event) => updateRow(draft.id, row.id, { amount: digitsToAmount(digitsOnly(event.target.value)) })}
                            />
                          </span>
                        </label>
                        <span className="draft-col-conf"><ConfidenceBadge value={row.confidence} /></span>
                      </div>
                    ))}
                  </div>
                </div>
              </div>

              <footer className="draft-foot">
                <div className="draft-selection">
                  <strong>{selectedCount}</strong> baris dipilih
                  <span className="summary-sep">·</span>
                  <Money value={selectedTotal(draft)} />
                  {dirty.has(draft.id) ? <span className="draft-dirty">Belum disimpan</span> : null}
                </div>
                <div className="draft-actions">
                  {canEdit ? (
                    <>
                      <button className="btn ghost sm" type="button" onClick={() => saveRows(draft)} disabled={!dirty.has(draft.id)}>
                        Simpan baris
                      </button>
                      <button className="btn ghost sm danger-text" type="button" onClick={() => reject(draft)} disabled={draftBusy}>
                        <X size={14} /> Tolak
                      </button>
                      <button className="btn primary sm" type="button" onClick={() => approve(draft)} disabled={draftBusy || !selectedCount}>
                        {draftBusy ? <Loader2 size={14} className="spin" /> : <CheckCheck size={14} />} Setujui {selectedCount || ''}
                      </button>
                    </>
                  ) : draft.status === 'approved' ? (
                    <button className="btn danger sm" type="button" onClick={() => rollback(draft)} disabled={draftBusy}>
                      {draftBusy ? <Loader2 size={14} className="spin" /> : <RotateCcw size={14} />} Rollback batch
                    </button>
                  ) : (
                    <span className="tiny muted">Draft {draft.status?.replace('_', ' ')}</span>
                  )}
                </div>
              </footer>
            </article>
          )
        })}
      </div>

      <Modal
        open={Boolean(preview)}
        onClose={() => setPreview(null)}
        title={preview?.original_name || 'Lampiran'}
        size="lg"
      >
        {preview ? (
          <div className="attachment-modal">
            {String(preview.mime || '').startsWith('image/') ? (
              <img src={preview.url || `/uploads/${preview.id}`} alt={preview.original_name || 'Lampiran'} />
            ) : (
              <a className="btn primary" href={preview.url || `/uploads/${preview.id}`} target="_blank" rel="noreferrer">
                <FileText size={16} /> Buka lampiran
              </a>
            )}
          </div>
        ) : null}
      </Modal>
    </div>
  )
}
