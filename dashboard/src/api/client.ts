const API_BASE = import.meta.env.VITE_API_BASE_URL || 'https://onepixel.link/api/v1'

class ApiError extends Error {
  status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const token = localStorage.getItem('token')
  const adminKey = localStorage.getItem('adminKey')

  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(options.headers as Record<string, string> || {}),
  }

  if (token) {
    headers['Authorization'] = `Bearer ${token}`
  }

  if (adminKey) {
    const adminKeyEnabled = localStorage.getItem('adminKeyEnabled') !== 'false'
    if (adminKeyEnabled) {
      headers['X-API-Key'] = adminKey
    }
  }

  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers,
  })

  if (response.status === 401) {
    localStorage.removeItem('token')
    localStorage.removeItem('user')
    const currentHash = window.location.hash
    if (!currentHash.startsWith('#/login') && !currentHash.startsWith('#/signup')) {
      window.location.hash = '#/login'
    }
    const body = await response.json().catch(() => ({ message: 'Unauthorized' }))
    throw new ApiError(401, body.message || 'Unauthorized')
  }

  if (!response.ok) {
    const body = await response.json().catch(() => ({ message: response.statusText }))
    throw new ApiError(response.status, body.message || response.statusText)
  }

  return response.json() as Promise<T>
}

export function get<T>(path: string): Promise<T> {
  return request<T>(path, { method: 'GET' })
}

export function post<T>(path: string, body?: unknown): Promise<T> {
  return request<T>(path, {
    method: 'POST',
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
}

export function put<T>(path: string, body: unknown): Promise<T> {
  return request<T>(path, { method: 'PUT', body: JSON.stringify(body) })
}

export function patch<T>(path: string, body: unknown): Promise<T> {
  return request<T>(path, { method: 'PATCH', body: JSON.stringify(body) })
}

export { ApiError }
