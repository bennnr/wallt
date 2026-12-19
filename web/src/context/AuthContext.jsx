import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { api, errorMessage } from '../lib/api.js'

const AuthContext = createContext(null)

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null)
  const [loading, setLoading] = useState(true)
  const [bootError, setBootError] = useState('')

  const bootstrap = useCallback(async () => {
    setLoading(true)
    setBootError('')
    try {
      const data = await api.auth.me()
      setUser(data?.user ?? null)
    } catch (error) {
      if (error?.status === 401) {
        setUser(null)
      } else {
        setBootError(errorMessage(error))
      }
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    bootstrap()
  }, [bootstrap])

  useEffect(() => {
    const onUnauthorized = () => setUser(null)
    window.addEventListener('wallt:unauthorized', onUnauthorized)
    return () => window.removeEventListener('wallt:unauthorized', onUnauthorized)
  }, [])

  const login = useCallback(async (email, password) => {
    const data = await api.auth.login({ email, password })
    setUser(data?.user ?? null)
    setBootError('')
    return data?.user
  }, [])

  const logout = useCallback(async () => {
    try {
      await api.auth.logout()
    } catch {
      /* clear local session regardless */
    }
    setUser(null)
  }, [])

  const value = useMemo(
    () => ({ user, loading, bootError, login, logout, refresh: bootstrap }),
    [user, loading, bootError, login, logout, bootstrap],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const value = useContext(AuthContext)
  if (!value) throw new Error('useAuth must be used inside AuthProvider')
  return value
}
