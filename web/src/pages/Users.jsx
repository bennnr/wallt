import { useEffect, useMemo, useState } from 'react'
import { KeyRound, LockKeyhole, Mail, Plus, RefreshCw, ShieldCheck, Trash2, UserPlus, Users as UsersIcon } from 'lucide-react'
import PageHeader from '../components/PageHeader.jsx'
import Modal from '../components/Modal.jsx'
import { EmptyState, ErrorState } from '../components/States.jsx'
import { SkeletonRows } from '../components/Skeleton.jsx'
import { useAuth } from '../context/AuthContext.jsx'
import { useConfirm } from '../context/ConfirmContext.jsx'
import { useToast } from '../context/ToastContext.jsx'
import { api, errorMessage } from '../lib/api.js'

const emptyForm = { name: '', email: '', password: '' }

export default function Users() {
  const { user } = useAuth()
  const { push } = useToast()
  const confirm = useConfirm()
  const [users, setUsers] = useState([])
  const [form, setForm] = useState(emptyForm)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [formError, setFormError] = useState('')
  const [resetTarget, setResetTarget] = useState(null)
  const [resetPassword, setResetPassword] = useState('')
  const [resetting, setResetting] = useState(false)
  const [resetError, setResetError] = useState('')

  const isOwner = user?.role === 'owner'

  const load = async (signal) => {
    setLoading(true)
    setError('')
    try {
      const result = await api.users.list(signal)
      setUsers(Array.isArray(result) ? result : [])
    } catch (err) {
      if (err?.name !== 'AbortError') setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (!isOwner) {
      setLoading(false)
      return undefined
    }
    const controller = new AbortController()
    load(controller.signal)
    return () => controller.abort()
  }, [isOwner])

  const admins = useMemo(() => users.filter((item) => item.role === 'admin'), [users])
  const owner = useMemo(() => users.find((item) => item.role === 'owner'), [users])

  const set = (field, value) => {
    setForm((current) => ({ ...current, [field]: value }))
    setFormError('')
  }

  const submit = async (event) => {
    event.preventDefault()
    setFormError('')
    if (!form.name.trim()) return setFormError('Nama wajib diisi.')
    if (!form.email.trim()) return setFormError('Email wajib diisi.')
    if (form.password.length < 8) return setFormError('Password minimal 8 karakter.')
    setSaving(true)
    try {
      await api.users.create({
        name: form.name.trim(),
        email: form.email.trim(),
        password: form.password,
      })
      push('Admin baru ditambahkan.')
      setForm(emptyForm)
      await load()
    } catch (err) {
      setFormError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  const openReset = (target) => {
    setResetTarget(target)
    setResetPassword('')
    setResetError('')
  }

  const submitReset = async (event) => {
    event.preventDefault()
    if (!resetTarget) return
    if (resetPassword.length < 8) {
      setResetError('Password minimal 8 karakter.')
      return
    }
    setResetting(true)
    setResetError('')
    try {
      await api.users.update(resetTarget.id, { password: resetPassword })
      push(`Password ${resetTarget.name} diperbarui.`)
      setResetTarget(null)
      setResetPassword('')
    } catch (err) {
      setResetError(errorMessage(err))
    } finally {
      setResetting(false)
    }
  }

  const remove = async (target) => {
    const ok = await confirm({
      title: 'Hapus admin?',
      message: `${target.name} tidak akan bisa login lagi. Data transaksi yang sudah diinput tetap tersimpan.`,
      confirmLabel: 'Hapus admin',
      danger: true,
    })
    if (!ok) return
    try {
      await api.users.remove(target.id)
      push('Admin dihapus.')
      await load()
    } catch (err) {
      push(errorMessage(err), 'error')
    }
  }

  if (!isOwner) {
    return (
      <div className="page-stack">
        <PageHeader eyebrow="Sistem" title="Pengguna admin" subtitle="Hanya owner yang dapat mengelola pengguna." />
        <div className="glass card">
          <EmptyState icon={LockKeyhole} title="Akses terbatas" message="Halaman ini hanya tersedia untuk owner." />
        </div>
      </div>
    )
  }

  return (
    <div className="page-stack">
      <PageHeader
        eyebrow="Sistem"
        title="Pengguna admin"
        subtitle="Tambahkan admin untuk membantu input. Semua admin berbagi satu ledger, jadi data langsung terlihat bersama."
        actions={
          <button className="btn ghost" type="button" onClick={() => load()} disabled={loading}>
            <RefreshCw size={16} className={loading ? 'spin' : ''} /> Muat ulang
          </button>
        }
      />

      {error ? <ErrorState message={error} onRetry={() => load()} /> : null}

      <section className="glass card users-add-card">
        <div className="card-head">
          <div>
            <h2><UserPlus size={17} /> Tambah admin</h2>
            <p>Admin bisa input, edit, dan menghapus transaksi. Pengaturan pengguna tetap khusus owner.</p>
          </div>
        </div>
        <form className="users-add-form" onSubmit={submit}>
          <label className="field">
            <span className="field-label">Nama</span>
            <input className="input" value={form.name} onChange={(event) => set('name', event.target.value)} placeholder="Nama admin" maxLength={100} autoComplete="off" />
          </label>
          <label className="field">
            <span className="field-label">Email</span>
            <span className="input-affix">
              <Mail size={15} />
              <input className="input" type="email" value={form.email} onChange={(event) => set('email', event.target.value)} placeholder="admin@contoh.com" maxLength={254} autoComplete="off" />
            </span>
          </label>
          <label className="field">
            <span className="field-label">Password awal</span>
            <span className="input-affix">
              <KeyRound size={15} />
              <input className="input" type="password" value={form.password} onChange={(event) => set('password', event.target.value)} placeholder="Minimal 8 karakter" autoComplete="new-password" />
            </span>
          </label>
          <button className="btn primary users-add-submit" type="submit" disabled={saving}>
            <Plus size={16} /> {saving ? 'Menambahkan…' : 'Tambah admin'}
          </button>
        </form>
        {formError ? <div className="form-error" role="alert">{formError}</div> : null}
      </section>

      <section className="glass card">
        <div className="card-head">
          <div><h2><UsersIcon size={17} /> Daftar pengguna</h2><p>{admins.length} admin · 1 owner</p></div>
        </div>
        {loading && !users.length ? <SkeletonRows rows={3} /> : null}
        {!loading && !users.length ? <EmptyState icon={UsersIcon} title="Belum ada pengguna" message="Tambahkan admin pertama di atas." /> : null}
        <div className="users-list">
          {owner ? (
            <div className="user-card user-card-owner">
              <div className="user-avatar">{owner.name?.slice(0, 1).toUpperCase() || 'O'}</div>
              <div className="user-main">
                <div className="user-name">{owner.name}<span className="role-badge owner"><ShieldCheck size={12} /> Owner</span></div>
                <span className="user-email"><Mail size={12} /> {owner.email}</span>
              </div>
              <span className="tiny muted">Akun utama</span>
            </div>
          ) : null}
          {admins.map((admin) => (
            <div className="user-card" key={admin.id}>
              <div className="user-avatar">{admin.name?.slice(0, 1).toUpperCase() || 'A'}</div>
              <div className="user-main">
                <div className="user-name">{admin.name}<span className="role-badge admin">Admin</span></div>
                <span className="user-email"><Mail size={12} /> {admin.email}</span>
                <span className="tiny muted">Dibuat {admin.created_at?.slice(0, 10) || '—'}</span>
              </div>
              <div className="user-actions">
                <button className="btn ghost sm" type="button" onClick={() => openReset(admin)}>
                  <KeyRound size={14} /> Reset password
                </button>
                <button className="icon-button ghost danger-button" type="button" aria-label={`Hapus ${admin.name}`} onClick={() => remove(admin)}>
                  <Trash2 size={16} />
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>

      <Modal
        open={Boolean(resetTarget)}
        onClose={() => setResetTarget(null)}
        title={`Reset password ${resetTarget?.name || ''}`}
        description="Admin akan memakai password baru pada login berikutnya."
        size="sm"
      >
        <form className="page-stack" onSubmit={submitReset}>
          <label className="field">
            <span className="field-label">Password baru</span>
            <input className="input" type="password" value={resetPassword} onChange={(event) => setResetPassword(event.target.value)} autoComplete="new-password" autoFocus />
          </label>
          {resetError ? <div className="form-error" role="alert">{resetError}</div> : null}
          <button className="btn primary" type="submit" disabled={resetting}>{resetting ? 'Menyimpan…' : 'Simpan password'}</button>
        </form>
      </Modal>
    </div>
  )
}
