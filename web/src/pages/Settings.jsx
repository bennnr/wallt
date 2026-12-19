import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Archive,
  ArchiveRestore,
  ArrowUpRight,
  Check,
  Copy,
  Database,
  Download,
  ExternalLink,
  KeyRound,
  Leaf,
  LogOut,
  MessageCircle,
  Moon,
  Palette,
  Pencil,
  Plus,
  RefreshCw,
  Send,
  ShieldCheck,
  Sun,
  Trash2,
} from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import Modal from '../components/Modal.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { SkeletonRows } from '../components/Skeleton.jsx'
import { useAuth } from '../context/AuthContext.jsx'
import { useTheme } from '../context/ThemeContext.jsx'
import { useConfirm } from '../context/ConfirmContext.jsx'
import { useToast } from '../context/ToastContext.jsx'
import { api, errorMessage } from '../lib/api.js'
import { formatTimestamp } from '../lib/dates.js'
import { formatNumber } from '../lib/money.js'
import { categoryColor, categoryIcon } from '../lib/visuals.jsx'

const PUBLIC_BASE_URL = import.meta.env.VITE_PUBLIC_BASE_URL || 'http://localhost:8088'
const KIND_LABEL = { expense: 'Pengeluaran', income: 'Pemasukan', saving: 'Tabungan' }
const KIND_ORDER = { expense: 0, income: 1, saving: 2 }
const COLORS = ['#7dd3fc', '#5eead4', '#c4b5fd', '#fca5a5', '#fcd34d', '#f9a8d4', '#86efac', '#93c5fd', '#fbbf24', '#67e8f9']
const ICONS = ['utensils', 'car', 'home', 'sparkles', 'basket', 'gamepad', 'shopping', 'users', 'briefcase', 'gift', 'trending', 'plane', 'receipt', 'zap', 'wifi', 'droplets', 'dumbbell', 'cloud', 'tv', 'heart', 'piggy', 'more', 'dollar']

function formatBytes(bytes) {
  const n = Number(bytes) || 0
  if (n >= 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1).replace('.', ',')} MB`
  if (n >= 1024) return `${Math.round(n / 1024)} KB`
  return `${n} B`
}

function formatCountdown(expiresAt) {
  if (!expiresAt) return ''
  const diff = new Date(expiresAt).getTime() - Date.now()
  if (!Number.isFinite(diff) || diff <= 0) return 'Kedaluwarsa'
  const minutes = Math.floor(diff / 60000)
  const seconds = Math.floor((diff % 60000) / 1000)
  return `${minutes}:${String(seconds).padStart(2, '0')}`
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

function CategoryForm({ open, onClose, initial, onSaved }) {
  const { push } = useToast()
  const [form, setForm] = useState({ name: '', kind: 'expense', group: 'Living', description: '', icon: 'dollar', color: COLORS[0] })
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!open) return
    setError('')
    setSaving(false)
    setForm({
      name: initial?.name || '',
      kind: initial?.kind || 'expense',
      group: initial?.group || 'Living',
      description: initial?.description || '',
      icon: initial?.icon || 'dollar',
      color: initial?.color || COLORS[0],
    })
  }, [open, initial])

  const submit = async (event) => {
    event.preventDefault()
    if (!form.name.trim()) return setError('Nama kategori wajib diisi.')
    if (!form.group.trim()) return setError('Grup kategori wajib diisi.')
    setSaving(true)
    setError('')
    try {
      const payload = {
        name: form.name.trim(),
        kind: form.kind,
        group: form.group.trim(),
        description: form.description.trim(),
        icon: form.icon,
        color: form.color,
      }
      if (initial?.id) await api.categories.update(initial.id, payload)
      else await api.categories.create(payload)
      push(initial?.id ? 'Kategori diperbarui.' : 'Kategori ditambahkan.')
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
      title={initial?.id ? 'Ubah kategori' : 'Kategori baru'}
      size="sm"
      footer={
        <>
          <button className="btn ghost" type="button" onClick={onClose}>Batal</button>
          <button className="btn primary" type="submit" form="category-form" disabled={saving}>
            {saving ? 'Menyimpan…' : 'Simpan'}
          </button>
        </>
      }
    >
      <form className="stack-form" id="category-form" onSubmit={submit}>
        {error ? <div className="form-error" role="alert">{error}</div> : null}
        <label className="field">
          <span className="field-label">Nama</span>
          <input className="input" value={form.name} maxLength={60} onChange={(event) => setForm((current) => ({ ...current, name: event.target.value }))} data-autofocus />
        </label>
        <div className="field-grid">
          <label className="field">
            <span className="field-label">Jenis</span>
            <select className="input" value={form.kind} onChange={(event) => setForm((current) => ({ ...current, kind: event.target.value }))}>
              <option value="expense">Pengeluaran</option>
              <option value="income">Pemasukan</option>
              <option value="saving">Tabungan</option>
            </select>
          </label>
          <label className="field">
            <span className="field-label">Grup</span>
            <input className="input" value={form.group} maxLength={40} onChange={(event) => setForm((current) => ({ ...current, group: event.target.value }))} />
          </label>
        </div>
        <label className="field">
          <span className="field-label">Deskripsi</span>
          <textarea className="input" rows={2} maxLength={240} value={form.description} onChange={(event) => setForm((current) => ({ ...current, description: event.target.value }))} />
        </label>
        <label className="field">
          <span className="field-label">Ikon</span>
          <select className="input" value={form.icon} onChange={(event) => setForm((current) => ({ ...current, icon: event.target.value }))}>
            {ICONS.map((icon) => <option key={icon} value={icon}>{icon}</option>)}
          </select>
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
                onClick={() => setForm((current) => ({ ...current, color }))}
                aria-label={`Pilih warna ${color}`}
                aria-pressed={form.color === color}
              />
            ))}
          </div>
        </div>
      </form>
    </Modal>
  )
}

export default function Settings() {
  const { user, logout } = useAuth()
  const { theme, setTheme } = useTheme()
  const { push } = useToast()
  const confirm = useConfirm()
  const navigate = useNavigate()
  const [stats, setStats] = useState(null)
  const [categories, setCategories] = useState([])
  const [links, setLinks] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [linkCode, setLinkCode] = useState(null)
  const [linkLoading, setLinkLoading] = useState(false)
  const [, setTick] = useState(0)
  const [categoryModal, setCategoryModal] = useState(null)
  const [showArchived, setShowArchived] = useState(false)
  const [exporting, setExporting] = useState('')
  const [password, setPassword] = useState({ current: '', next: '', confirm: '' })
  const [passwordError, setPasswordError] = useState('')
  const [passwordSaving, setPasswordSaving] = useState(false)
  const [showPassword, setShowPassword] = useState(false)

  const load = useCallback(async (signal) => {
    setLoading(true)
    setError('')
    try {
      const [statsData, categoryList, linkList] = await Promise.all([
        api.stats(signal),
        api.categories.list(undefined, signal),
        api.telegram.links(signal),
      ])
      setStats(statsData || null)
      setCategories(Array.isArray(categoryList) ? categoryList : [])
      setLinks(Array.isArray(linkList) ? linkList : [])
    } catch (err) {
      if (err?.name === 'AbortError') return
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    const controller = new AbortController()
    load(controller.signal)
    return () => controller.abort()
  }, [load])

  useEffect(() => {
    if (!linkCode) return undefined
    const timer = window.setInterval(() => setTick((value) => value + 1), 1000)
    return () => window.clearInterval(timer)
  }, [linkCode])

  const grouped = useMemo(() => {
    const filtered = categories.filter((category) => showArchived || !category.archived)
    const map = new Map()
    for (const category of filtered) {
      const key = `${category.kind}:${category.group || 'Lainnya'}`
      if (!map.has(key)) map.set(key, { kind: category.kind, group: category.group || 'Lainnya', items: [] })
      map.get(key).items.push(category)
    }
    return [...map.values()]
      .sort((a, b) => (KIND_ORDER[a.kind] ?? 9) - (KIND_ORDER[b.kind] ?? 9) || a.group.localeCompare(b.group))
      .map((group) => ({ ...group, items: group.items.sort((a, b) => a.name.localeCompare(b.name)) }))
  }, [categories, showArchived])

  const generateCode = async () => {
    setLinkLoading(true)
    try {
      const result = await api.telegram.linkCode()
      setLinkCode(result)
      setTick(0)
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setLinkLoading(false)
    }
  }

  const removeLink = async (link) => {
    const ok = await confirm({
      title: 'Putuskan tautan Telegram?',
      message: `Chat ${link.username ? `@${link.username}` : link.telegram_user_id} tidak akan bisa mengirim transaksi sampai ditautkan ulang.`,
      confirmLabel: 'Putuskan',
      danger: true,
    })
    if (!ok) return
    try {
      await api.telegram.remove(link.id)
      push('Tautan Telegram diputus.')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const toggleCategory = async (category) => {
    try {
      await api.categories.update(category.id, { archived: !category.archived })
      push(category.archived ? 'Kategori diaktifkan.' : 'Kategori diarsipkan.')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const removeCategory = async (category) => {
    const ok = await confirm({
      title: 'Hapus kategori?',
      message: `${category.name} akan dihapus. Jika sudah dipakai transaksi, server akan mengarsipkannya agar histori tetap utuh.`,
      confirmLabel: 'Hapus',
      danger: true,
    })
    if (!ok) return
    try {
      await api.categories.remove(category.id)
      push('Kategori dihapus atau diarsipkan.')
      load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  const doExport = async (kind) => {
    setExporting(kind)
    try {
      const filename = kind === 'json' ? await api.exportJson() : await api.backup()
      push(`Unduhan dimulai: ${filename}`)
    } catch (err) {
      push(errorMessage(err), 'error')
    } finally {
      setExporting('')
    }
  }

  const changePassword = async (event) => {
    event.preventDefault()
    setPasswordError('')
    if (!password.current) return setPasswordError('Masukkan password saat ini.')
    if (password.next.length < 8) return setPasswordError('Password baru minimal 8 karakter.')
    if (password.next !== password.confirm) return setPasswordError('Konfirmasi password tidak sama.')
    setPasswordSaving(true)
    try {
      await api.auth.changePassword({ current_password: password.current, new_password: password.next })
      setPassword({ current: '', next: '', confirm: '' })
      push('Password diperbarui.')
    } catch (err) {
      setPasswordError(errorMessage(err))
    } finally {
      setPasswordSaving(false)
    }
  }

  const copyCode = async (code) => {
    const ok = await copyText(code)
    push(ok ? 'Kode link disalin.' : 'Gagal menyalin kode.', ok ? 'success' : 'error')
  }

  const deepLink = linkCode?.deep_link || (linkCode?.code ? `${PUBLIC_BASE_URL}?start=${linkCode.code}` : '')

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Sistem"
        title="Pengaturan"
        subtitle="Tautkan Telegram, rapikan kategori, dan unduh cadangan data milikmu."
        actions={
          <button className="btn ghost" type="button" onClick={() => load()} disabled={loading}>
            <RefreshCw size={16} className={loading ? 'spin' : ''} /> Muat ulang
          </button>
        }
      />

      {error ? <ErrorState message={error} onRetry={() => load()} /> : null}

      <section className="glass profile-strip">
        <span className="avatar large" aria-hidden="true">{String(user?.name || user?.email || 'W').slice(0, 2).toUpperCase()}</span>
        <div className="profile-copy">
          <span className="page-eyebrow">Pemilik</span>
          <strong>{user?.name || 'Pemilik wallt'}</strong>
          <span>{user?.email}</span>
        </div>
        <span className="chip">{user?.role || 'owner'}</span>
        <span className="tiny muted">Sejak {formatTimestamp(user?.created_at) || '—'}</span>
      </section>

      <div className="settings-grid">
        <section className="glass card telegram-card">
          <div className="card-head">
            <div>
              <h2><MessageCircle size={18} /> Telegram</h2>
              <p>Kirim teks atau screenshot mutasi; hasilnya masuk draft.</p>
            </div>
          </div>

          {linkCode ? (
            <div className="link-code-box">
              <div className="link-code-top">
                <span className="tiny muted">Kode tautan</span>
                <span className={`chip ${formatCountdown(linkCode.expires_at) === 'Kedaluwarsa' ? 'warning' : 'success'}`}>
                  {formatCountdown(linkCode.expires_at) || 'Aktif'}
                </span>
              </div>
              <div className="link-code-value">
                <strong>{linkCode.code}</strong>
                <button className="icon-button ghost" type="button" onClick={() => copyCode(linkCode.code)} aria-label="Salin kode">
                  <Copy size={16} />
                </button>
              </div>
              <p className="tiny muted">Kirim <code>/link {linkCode.code}</code> ke bot, atau buka tautan undangan.</p>
              <div className="link-code-actions">
                {deepLink ? (
                  <a className="btn primary sm" href={deepLink} target="_blank" rel="noreferrer">
                    <ExternalLink size={14} /> Buka Telegram
                  </a>
                ) : null}
                <button className="btn ghost sm" type="button" onClick={generateCode} disabled={linkLoading}>
                  <RefreshCw size={14} /> Kode baru
                </button>
              </div>
            </div>
          ) : (
            <div className="telegram-empty">
              <span className="telegram-glyph"><Send size={20} /></span>
              <p>Buat kode sekali pakai untuk menautkan chat Telegram ke akun ini. Kode berumur pendek.</p>
              <button className="btn primary sm" type="button" onClick={generateCode} disabled={linkLoading}>
                {linkLoading ? 'Membuat…' : 'Buat kode link'}
              </button>
            </div>
          )}

          <div className="linked-list">
            <div className="section-mini-head">
              <h3>Chat tertaut</h3>
              <span className="tiny muted">{links.length}</span>
            </div>
            {links.length ? links.map((link) => (
              <div className="linked-item" key={link.id}>
                <span className="linked-avatar"><Send size={14} /></span>
                <div>
                  <strong>{link.username ? `@${link.username}` : `User ${link.telegram_user_id}`}</strong>
                  <span className="tiny muted">Chat {link.chat_id || link.telegram_user_id} · {formatTimestamp(link.created_at)}</span>
                </div>
                <button className="icon-button ghost danger-text" type="button" onClick={() => removeLink(link)} aria-label="Putuskan tautan">
                  <Trash2 size={15} />
                </button>
              </div>
            )) : (
              <p className="hint">Belum ada chat tertaut. Bot hanya menerima perintah dari chat yang ditautkan.</p>
            )}
          </div>
        </section>

        <section className="glass card">
          <div className="card-head">
            <div>
              <h2><Palette size={18} /> Tampilan</h2>
              <p>Tema disimpan di perangkat ini.</p>
            </div>
          </div>
          <div className="theme-options">
            <button className={`theme-option${theme === 'frost' ? ' active' : ''}`} type="button" onClick={() => setTheme('frost')}>
              <span className="theme-preview frost"><Sun size={16} /></span>
              <span><strong>Frost</strong><span className="tiny muted">Terang, sejuk, kontras lembut.</span></span>
              {theme === 'frost' ? <Check size={16} /> : null}
            </button>
            <button className={`theme-option${theme === 'emerald' ? ' active' : ''}`} type="button" onClick={() => setTheme('emerald')}>
              <span className="theme-preview emerald"><Leaf size={16} /></span>
              <span><strong>Emerald</strong><span className="tiny muted">Hijau, segar, liquid glass.</span></span>
              {theme === 'emerald' ? <Check size={16} /> : null}
            </button>
            <button className={`theme-option${theme === 'obsidian' ? ' active' : ''}`} type="button" onClick={() => setTheme('obsidian')}>
              <span className="theme-preview obsidian"><Moon size={16} /></span>
              <span><strong>Obsidian</strong><span className="tiny muted">Gelap, fokus, ambient glass.</span></span>
              {theme === 'obsidian' ? <Check size={16} /> : null}
            </button>
          </div>

          <div className="settings-divider" />
          <form className="stack-form" onSubmit={changePassword}>
            <div className="section-mini-head">
              <h3><KeyRound size={15} /> Ganti password</h3>
              <button className="link-button" type="button" onClick={() => setShowPassword((value) => !value)}>
                {showPassword ? 'Sembunyikan' : 'Tampilkan'}
              </button>
            </div>
            {passwordError ? <div className="form-error" role="alert">{passwordError}</div> : null}
            <label className="field compact">
              <span className="field-label">Password saat ini</span>
              <input className="input" type={showPassword ? 'text' : 'password'} autoComplete="current-password" value={password.current} onChange={(event) => setPassword((current) => ({ ...current, current: event.target.value }))} />
            </label>
            <div className="field-grid">
              <label className="field compact">
                <span className="field-label">Password baru</span>
                <input className="input" type={showPassword ? 'text' : 'password'} autoComplete="new-password" value={password.next} onChange={(event) => setPassword((current) => ({ ...current, next: event.target.value }))} />
              </label>
              <label className="field compact">
                <span className="field-label">Ulangi</span>
                <input className="input" type={showPassword ? 'text' : 'password'} autoComplete="new-password" value={password.confirm} onChange={(event) => setPassword((current) => ({ ...current, confirm: event.target.value }))} />
              </label>
            </div>
            <button className="btn primary sm align-start" type="submit" disabled={passwordSaving}>
              {passwordSaving ? 'Menyimpan…' : 'Perbarui password'}
            </button>
          </form>

          <div className="settings-divider" />
          <button
            className="btn ghost danger-text block"
            type="button"
            onClick={async () => {
              const ok = await confirm({ title: 'Keluar dari wallt?', message: 'Cookie sesi akan dihapus dari browser ini.', confirmLabel: 'Keluar', danger: true })
              if (!ok) return
              await logout()
              navigate('/login', { replace: true })
            }}
          >
            <LogOut size={15} /> Keluar dari sesi ini
          </button>
        </section>

        <section className="glass card data-card">
          <div className="card-head">
            <div>
              <h2><Database size={18} /> Data & cadangan</h2>
              <p>JSON portabel atau snapshot SQLite konsisten.</p>
            </div>
          </div>
          {loading && !stats ? <SkeletonRows rows={4} /> : null}
          {stats ? (
            <div className="stats-grid">
              <div><span className="tiny muted">Transaksi</span><strong>{formatNumber(stats.transactions)}</strong></div>
              <div><span className="tiny muted">Akun</span><strong>{formatNumber(stats.accounts)}</strong></div>
              <div><span className="tiny muted">Kategori</span><strong>{formatNumber(stats.categories)}</strong></div>
              <div><span className="tiny muted">Ukuran DB</span><strong>{formatBytes(stats.db_bytes)}</strong></div>
            </div>
          ) : null}
          <p className="tiny muted">Backup terakhir: {stats?.last_backup_at ? formatTimestamp(stats.last_backup_at) : 'belum tercatat'}</p>
          <div className="data-actions">
            <button className="btn ghost" type="button" onClick={() => doExport('json')} disabled={Boolean(exporting)}>
              <Download size={15} /> {exporting === 'json' ? 'Menyiapkan…' : 'Export JSON'}
            </button>
            <button className="btn ghost" type="button" onClick={() => doExport('sqlite')} disabled={Boolean(exporting)}>
              <Database size={15} /> {exporting === 'sqlite' ? 'Menyiapkan…' : 'Backup SQLite'}
            </button>
          </div>
          <p className="hint">File backup berisi seluruh data keuangan. Simpan di tempat aman dan jangan bagikan.</p>
        </section>

        <section className="glass card categories-card">
          <div className="card-head">
            <div>
              <h2><ShieldCheck size={18} /> Kategori</h2>
              <p>Kelompokkan pengeluaran, pemasukan, dan tabungan.</p>
            </div>
            <div className="categories-head-actions">
              <label className="filter-check">
                <input type="checkbox" checked={showArchived} onChange={(event) => setShowArchived(event.target.checked)} />
                Arsip
              </label>
              <button className="btn ghost sm" type="button" onClick={() => setCategoryModal({})}>
                <Plus size={14} /> Kategori
              </button>
            </div>
          </div>

          {loading && !categories.length ? <SkeletonRows rows={6} /> : null}

          {!loading && !categories.length ? (
            <EmptyState compact icon={ShieldCheck} title="Belum ada kategori" message="Tambahkan kategori pertama untuk mulai mencatat." />
          ) : null}

          <div className="category-groups">
            {grouped.map((group) => (
              <div className="category-group" key={`${group.kind}-${group.group}`}>
                <div className="category-group-head">
                  <span className={`kind-dot kind-${group.kind}`} />
                  <span>{group.group}</span>
                  <span className="chip muted">{KIND_LABEL[group.kind] || group.kind}</span>
                  <span className="tiny muted">{group.items.length}</span>
                </div>
                <div className="category-list">
                  {group.items.map((category) => {
                    const Icon = categoryIcon(category)
                    return (
                      <div className={`category-item${category.archived ? ' archived' : ''}`} key={category.id}>
                        <span className="category-item-icon" style={{ '--accent': categoryColor(category) }}><Icon size={15} /></span>
                        <div className="category-item-copy">
                          <strong>{category.name}</strong>
                          <span>{category.description || 'Tanpa deskripsi'}</span>
                        </div>
                        {category.archived ? <span className="chip muted">Arsip</span> : null}
                        <div className="category-item-actions">
                          <button className="icon-button ghost" type="button" onClick={() => setCategoryModal(category)} aria-label={`Ubah ${category.name}`}><Pencil size={14} /></button>
                          <button className="icon-button ghost" type="button" onClick={() => toggleCategory(category)} aria-label={category.archived ? `Aktifkan ${category.name}` : `Arsipkan ${category.name}`}>
                            {category.archived ? <ArchiveRestore size={14} /> : <Archive size={14} />}
                          </button>
                          <button className="icon-button ghost danger-text" type="button" onClick={() => removeCategory(category)} aria-label={`Hapus ${category.name}`}><Trash2 size={14} /></button>
                        </div>
                      </div>
                    )
                  })}
                </div>
              </div>
            ))}
          </div>
        </section>
      </div>

      <footer className="settings-foot">
        <span>wallt · self-hosted personal finance</span>
        <a href="/api/export" className="link-button" onClick={(event) => { event.preventDefault(); doExport('json') }}>
          <ArrowUpRight size={13} /> API export
        </a>
      </footer>

      <CategoryForm open={Boolean(categoryModal)} onClose={() => setCategoryModal(null)} initial={categoryModal?.id ? categoryModal : null} onSaved={load} />
    </div>
  )
}
