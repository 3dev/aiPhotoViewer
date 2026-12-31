import type { ApiErrorBody, Person } from '@/types/api'

export class ApiError extends Error {
  status: number
  code: string
  existingPerson?: Person

  constructor(status: number, code: string, message: string, existingPerson?: Person) {
    super(message)
    this.status = status
    this.code = code
    this.existingPerson = existingPerson
  }
}

let refreshPromise: Promise<boolean> | null = null

async function tryRefreshSession(): Promise<boolean> {
  if (!refreshPromise) {
    refreshPromise = fetch('/api/auth/refresh', {
      method: 'POST',
      credentials: 'include',
    })
      .then((res) => res.ok)
      .catch(() => false)
      .finally(() => {
        refreshPromise = null
      })
  }
  return refreshPromise
}

export function resetRefreshStateForTests() {
  refreshPromise = null
}

const SKIP_REFRESH_PATHS = new Set([
  '/api/auth/login',
  '/api/auth/register',
  '/api/auth/refresh',
  '/api/auth/logout',
])

export async function apiRequest<T>(
  path: string,
  init: RequestInit = {},
  isRetry = false,
): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  const res = await fetch(path, {
    ...init,
    headers,
    credentials: 'include',
  })

  if (res.status === 401 && !isRetry && !SKIP_REFRESH_PATHS.has(path)) {
    const refreshed = await tryRefreshSession()
    if (refreshed) {
      return apiRequest<T>(path, init, true)
    }
  }

  if (!res.ok) {
    let body: ApiErrorBody | null = null
    try {
      body = (await res.json()) as ApiErrorBody
    } catch {
      // ignore non-JSON error bodies
    }
    throw new ApiError(
      res.status,
      body?.error?.code ?? 'HTTP_ERROR',
      body?.error?.message || res.statusText || `Request failed (HTTP ${res.status})`,
      body?.error?.existing_person,
    )
  }

  if (res.status === 204) {
    return undefined as T
  }
  return (await res.json()) as T
}
