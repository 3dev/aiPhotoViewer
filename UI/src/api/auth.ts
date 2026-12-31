import { apiRequest } from './client'
import type { AuthResponse } from '@/types/api'

export const authApi = {
  me: () => apiRequest<AuthResponse>('/api/auth/me'),
  register: (payload: { email: string; username: string; password: string }) =>
    apiRequest<AuthResponse>('/api/auth/register', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  login: (payload: { identifier: string; password: string }) =>
    apiRequest<AuthResponse>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  logout: () => apiRequest<void>('/api/auth/logout', { method: 'POST' }),
}
