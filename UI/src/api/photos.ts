import { apiRequest } from './client'
import type {
  BBox,
  BatchUploadResponse,
  Photo,
  PhotoListResponse,
  PhotoStatus,
} from '@/types/api'

export const photosApi = {
  list: (params: { status?: PhotoStatus | 'all'; page?: number; limit?: number } = {}) => {
    const qs = new URLSearchParams()
    if (params.status) qs.set('status', params.status)
    if (params.page) qs.set('page', String(params.page))
    if (params.limit) qs.set('limit', String(params.limit))
    const query = qs.toString()
    return apiRequest<PhotoListResponse>(`/api/photos${query ? `?${query}` : ''}`)
  },
  get: (id: string) => apiRequest<Photo>(`/api/photos/${encodeURIComponent(id)}`),
  uploadBatch: (files: File[], signal?: AbortSignal) => {
    const form = new FormData()
    files.forEach((f) => form.append('files', f))
    return apiRequest<BatchUploadResponse>('/api/photos', {
      method: 'POST',
      body: form,
      signal,
    })
  },
  delete: (id: string) =>
    apiRequest<void>(`/api/photos/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  tagFace: (photoId: string, faceId: string, payload: { action: 'tag' | 'ignore'; name?: string }) =>
    apiRequest<Photo>(
      `/api/photos/${encodeURIComponent(photoId)}/faces/${encodeURIComponent(faceId)}`,
      { method: 'PUT', body: JSON.stringify(payload) },
    ),
  addManualFace: (photoId: string, payload: { bbox: BBox; name?: string }) =>
    apiRequest<Photo>(`/api/photos/${encodeURIComponent(photoId)}/faces`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteOrResetFace: (photoId: string, faceId: string) =>
    apiRequest<Photo>(
      `/api/photos/${encodeURIComponent(photoId)}/faces/${encodeURIComponent(faceId)}`,
      { method: 'DELETE' },
    ),
  completeTagging: (photoId: string) =>
    apiRequest<Photo>(`/api/photos/${encodeURIComponent(photoId)}/complete-tagging`, {
      method: 'POST',
    }),
  thumbnailUrl: (id: string) => `/api/photos/${encodeURIComponent(id)}/thumbnail`,
  originalUrl: (id: string) => `/api/photos/${encodeURIComponent(id)}/original`,
}
