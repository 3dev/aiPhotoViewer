import { apiRequest } from './client'
import type { Person, SearchResponse } from '@/types/api'

export const searchApi = {
  search: (q: string, page = 1, limit = 24) => {
    const qs = new URLSearchParams({ q, page: String(page), limit: String(limit) })
    return apiRequest<SearchResponse>(`/api/search?${qs.toString()}`)
  },
  autocompletePeople: (prefix: string, limit = 10) => {
    const qs = new URLSearchParams({ prefix, limit: String(limit) })
    return apiRequest<{ items: Person[] }>(`/api/search/people?${qs.toString()}`)
  },
}
