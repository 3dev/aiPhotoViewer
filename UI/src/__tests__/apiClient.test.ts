import { beforeEach, describe, expect, it, vi } from 'vitest'
import { apiRequest, ApiError, resetRefreshStateForTests } from '@/api/client'

describe('apiRequest silent refresh', () => {
  beforeEach(() => {
    resetRefreshStateForTests()
    vi.restoreAllMocks()
  })

  it('refreshes session once on 401 and retries original request', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ error: { code: 'UNAUTHORIZED', message: 'expired' } }), { status: 401 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ user: { id: 'u1' } }), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ items: ['ok'] }), { status: 200 }))

    vi.stubGlobal('fetch', fetchMock)

    const res = await apiRequest<{ items: string[] }>('/api/photos')
    expect(res.items).toEqual(['ok'])
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(fetchMock).toHaveBeenNthCalledWith(2, '/api/auth/refresh', {
      method: 'POST',
      credentials: 'include',
    })
  })

  it('throws ApiError when refresh fails', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ error: { code: 'UNAUTHORIZED', message: 'expired' } }), { status: 401 }))
      .mockResolvedValueOnce(new Response(null, { status: 401 }))

    vi.stubGlobal('fetch', fetchMock)

    await expect(apiRequest('/api/photos')).rejects.toBeInstanceOf(ApiError)
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})
