import { apiRequest } from './client'
import type { Person } from '@/types/api'

export const peopleApi = {
  list: (prefix = '') => {
    const qs = prefix ? `?prefix=${encodeURIComponent(prefix)}` : ''
    return apiRequest<{ items: Person[] }>(`/api/people${qs}`)
  },
  rename: (personId: string, payload: { display_name: string; merge?: boolean }) =>
    apiRequest<Person>(`/api/people/${encodeURIComponent(personId)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  merge: (sourceId: string, targetPersonId: string) =>
    apiRequest<{ target_person: Person }>(`/api/people/${encodeURIComponent(sourceId)}/merge`, {
      method: 'POST',
      body: JSON.stringify({ target_person_id: targetPersonId }),
    }),
  delete: (personId: string) =>
    apiRequest<void>(`/api/people/${encodeURIComponent(personId)}`, {
      method: 'DELETE',
    }),
}
