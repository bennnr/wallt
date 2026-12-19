import { useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { Eye, EyeOff, Leaf, Moon, Sun } from 'lucide-react'
import Logo from '../components/Logo.jsx'
import { useAuth } from '../context/AuthContext.jsx'
import { useTheme } from '../context/ThemeContext.jsx'
import { errorMessage } from '../lib/api.js'

const WAVE_PATH = 'M0 20 Q75 2 150 20 T300 20 T450 20 T600 20 T750 20 T900 20 T1050 20 T1200 20 V40 H0Z'

export default function Login() {
  const { login } = useAuth()
  const { theme, toggleTheme } = useTheme()
  const navigate = useNavigate()
  const location = useLocation()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [error, setError] = useState('')
  const [fieldError, setFieldError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event) => {
    event.preventDefault()
    setError('')
    setFieldError('')
    if (!email.trim()) {
      setError('Masukkan email.')
      setFieldError('email')
      return
    }
    if (!password) {
      setError('Masukkan password.')
      setFieldError('password')
      return
    }
    setSubmitting(true)
    try {
      await login(email.trim(), password)
      const from = location.state?.from?.pathname
      navigate(from && from !== '/login' ? from : '/', { replace: true })
    } catch (err) {
      if (err?.status === 401) setError('Email atau password salah.')
      else setError(errorMessage(err))
      setPassword('')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="login-shell login-simple">
      <div className="login-liquid" aria-hidden="true">
        <svg className="hero-wave back" viewBox="0 0 1200 40" preserveAspectRatio="none"><path d={WAVE_PATH} /></svg>
        <svg className="hero-wave front" viewBox="0 0 1200 40" preserveAspectRatio="none"><path d={WAVE_PATH} /></svg>
        <span className="hero-body" />
      </div>

      <button
        className="icon-button ghost login-theme"
        type="button"
        onClick={toggleTheme}
        aria-label="Ganti tema"
      >
        {theme === 'frost' ? <Moon size={18} /> : theme === 'obsidian' ? <Leaf size={18} /> : <Sun size={18} />}
      </button>

      <main className="login-center">
        <Logo size={80} />

        <div className="glass login-card login-card-simple">
          <form onSubmit={submit} noValidate aria-label="Masuk ke wallt">
            {error ? (
              <div className="form-error" role="alert">{error}</div>
            ) : null}
            <label className={`field${fieldError === 'email' ? ' invalid' : ''}`}>
              <span className="field-label">Email</span>
              <input
                className="input"
                type="email"
                name="email"
                autoComplete="username"
                inputMode="email"
                placeholder="nama@domain.com"
                value={email}
                onChange={(event) => {
                  setEmail(event.target.value)
                  setFieldError('')
                }}
                aria-invalid={fieldError === 'email'}
                autoFocus
              />
            </label>
            <label className={`field${fieldError === 'password' ? ' invalid' : ''}`}>
              <span className="field-label">Password</span>
              <span className="input-affix password-field">
                <input
                  className="input"
                  type={showPassword ? 'text' : 'password'}
                  name="password"
                  autoComplete="current-password"
                  placeholder="••••••••"
                  value={password}
                  onChange={(event) => {
                    setPassword(event.target.value)
                    setFieldError('')
                  }}
                  aria-invalid={fieldError === 'password'}
                />
                <button
                  type="button"
                  className="icon-button ghost"
                  onClick={() => setShowPassword((value) => !value)}
                  aria-label={showPassword ? 'Sembunyikan password' : 'Tampilkan password'}
                >
                  {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                </button>
              </span>
            </label>
            <button className="btn primary login-submit" type="submit" disabled={submitting}>
              {submitting ? 'Memeriksa…' : 'Masuk'}
            </button>
          </form>
        </div>
      </main>
    </div>
  )
}
