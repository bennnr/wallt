const API_ROOT = '/api'

export class ApiError extends Error {
  constructor(message, { status = 0, code = 'network_error', field = null, payload = null } = {}) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.field = field
    this.payload = payload
  }
}

function emitUnauthorized(path) {
  if (typeof window === 'undefined') return
  if (path.startsWith('/auth/login') || path.startsWith('/auth/me')) return
  window.dispatchEvent(new CustomEvent('wallt:unauthorized'))
}

export function withQuery(path, query = {}) {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null || value === '') continue
    params.set(key, String(value))
  }
  const suffix = params.toString()
  return suffix ? `${path}?${suffix}` : path
}

export async function request(path, options = {}) {
  const { method = 'GET', body, headers = {}, signal, formData = false } = options
  const init = {
    method,
    credentials: 'include',
    headers: { Accept: 'application/json', ...headers },
    signal,
  }
  if (body !== undefined) {
    if (formData) {
      init.body = body
    } else {
      init.headers['Content-Type'] = 'application/json'
      init.body = JSON.stringify(body)
    }
  }

  let response
  try {
    response = await fetch(`${API_ROOT}${path}`, init)
  } catch (error) {
    if (error.name === 'AbortError') throw error
    throw new ApiError('Tidak dapat menghubungi server.', { status: 0, code: 'network_error' })
  }

  if (response.status === 401) emitUnauthorized(path)

  let payload = null
  const contentType = response.headers.get('content-type') || ''
  if (response.status !== 204) {
    if (contentType.includes('application/json')) {
      payload = await response.json().catch(() => null)
    } else {
      payload = await response.text().catch(() => '')
    }
  }

  if (!response.ok) {
    const err = payload && typeof payload === 'object' ? payload.error : null
    throw new ApiError(err?.message || `Permintaan gagal (${response.status}).`, {
      status: response.status,
      code: err?.code || (response.status === 401 ? 'unauthenticated' : 'request_failed'),
      field: err?.field || null,
      payload,
    })
  }

  return payload
}

const get = (path, query, signal) => request(withQuery(path, query), { signal })
const post = (path, body, extra = {}) => request(path, { method: 'POST', body, ...extra })
const patch = (path, body) => request(path, { method: 'PATCH', body })
const del = (path) => request(path, { method: 'DELETE' })

export function upload(path, file, fields = {}) {
  const data = new FormData()
  data.append('file', file)
  for (const [key, value] of Object.entries(fields)) {
    if (value !== undefined && value !== null) data.append(key, value)
  }
  return request(path, { method: 'POST', body: data, formData: true })
}

export async function download(path, fallbackName) {
  const response = await fetch(`${API_ROOT}${path}`, { credentials: 'include' })
  if (response.status === 401) {
    emitUnauthorized(path)
    throw new ApiError('Sesi berakhir.', { status: 401, code: 'unauthenticated' })
  }
  if (!response.ok) throw new ApiError('Unduhan gagal.', { status: response.status, code: 'download_failed' })
  const disposition = response.headers.get('content-disposition') || ''
  const match = disposition.match(/filename="?([^";]+)"?/i)
  const filename = match?.[1] || fallbackName
  const blob = await response.blob()
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  setTimeout(() => URL.revokeObjectURL(url), 2000)
  return filename
}

export const api = {
  auth: {
    me: (signal) => request('/auth/me', { signal }),
    login: (body) => post('/auth/login', body),
    logout: () => post('/auth/logout', {}),
    changePassword: (body) => post('/auth/password', body),
  },
  accounts: {
    list: (signal, month) => get('/accounts', { month }, signal),
    create: (body) => post('/accounts', body),
    update: (id, body) => patch(`/accounts/${id}`, body),
    remove: (id) => del(`/accounts/${id}`),
    transfer: (id, body) => post(`/accounts/${id}/transfer`, body),
  },
  categories: {
    list: (kind, signal) => get('/categories', kind ? { kind } : undefined, signal),
    create: (body) => post('/categories', body),
    update: (id, body) => patch(`/categories/${id}`, body),
    remove: (id) => del(`/categories/${id}`),
  },
  transactions: {
    list: (query, signal) => get('/transactions', query, signal),
    get: (id) => request(`/transactions/${id}`),
    create: (body) => post('/transactions', body),
    update: (id, body) => patch(`/transactions/${id}`, body),
    remove: (id) => del(`/transactions/${id}`),
    bulkRemove: (ids) => del(`/transactions?ids=${ids.join(',')}`),
  },
  dayNotes: {
    list: (from, to, signal) => get('/day-notes', { from, to }, signal),
    put: (date, note) => request(`/day-notes/${date}`, { method: 'PUT', body: { note } }),
  },
  dashboard: {
    get: (month, accountId, signal) => get('/dashboard', { month, account_id: accountId }, signal),
  },
  review: {
    get: (year, signal) => get('/review', { year }, signal),
  },
  users: {
    list: (signal) => get('/users', undefined, signal),
    create: (body) => request('/users', { method: 'POST', body }),
    update: (id, body) => request(`/users/${id}`, { method: 'PATCH', body }),
    remove: (id) => del(`/users/${id}`),
  },
  budgets: {
    list: (month, signal) => get('/budgets', { month }, signal),
    base: (month, signal) => get('/budgets/base', { month }, signal),
    setBase: (body) => request('/budgets/base', { method: 'PUT', body }),
    upsert: (body) => request('/budgets', { method: 'PUT', body }),
    bulk: (body) => request('/budgets/bulk', { method: 'PUT', body }),
    remove: (id) => del(`/budgets/${id}`),
  },
  bills: {
    list: (month, signal) => get('/bills', month ? { month } : undefined, signal),
    create: (body) => post('/bills', body),
    update: (id, body) => patch(`/bills/${id}`, body),
    remove: (id) => del(`/bills/${id}`),
    pay: (id, body) => post(`/bills/${id}/pay`, body),
    unpay: (id, body) => post(`/bills/${id}/unpay`, body),
  },
  allocations: {
    list: (signal) => get('/allocations', undefined, signal),
    create: (body) => post('/allocations', body),
    update: (id, body) => patch(`/allocations/${id}`, body),
    remove: (id) => del(`/allocations/${id}`),
    preview: (body) => post('/allocations/preview', body),
    apply: (body) => post('/allocations/apply', body),
  },
  drafts: {
    list: (status, signal) => get('/drafts', { status }, signal),
    get: (id) => request(`/drafts/${id}`),
    create: (body) => post('/drafts', body),
    upload: (file, caption) => upload('/drafts', file, caption ? { caption } : {}),
    update: (id, body) => patch(`/drafts/${id}`, body),
    approve: (id, body) => post(`/drafts/${id}/approve`, body),
    reject: (id) => post(`/drafts/${id}/reject`, {}),
    rollback: (id) => post(`/drafts/${id}/rollback`, {}),
  },
  attachments: {
    upload: (file) => upload('/attachments', file),
    remove: (id) => del(`/attachments/${id}`),
  },
  telegram: {
    linkCode: () => post('/telegram/link-code', {}),
    links: (signal) => get('/telegram/links', undefined, signal),
    remove: (id) => del(`/telegram/links/${id}`),
  },
  stats: (signal) => get('/stats', undefined, signal),
  exportJson: () => download('/export', 'wallt-export.json'),
  backup: () => download('/backup', 'wallt-backup.sqlite'),
}

export function errorMessage(error) {
  if (error instanceof ApiError) return error.message
  return error?.message || 'Terjadi kesalahan.'
}
