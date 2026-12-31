import { describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { PhotoLightbox } from '@/components/PhotoLightbox'
import { photosApi } from '@/api/photos'
import { searchApi } from '@/api/search'
import type { Photo } from '@/types/api'

const samplePhoto: Photo = {
  id: 'pho_1',
  original_filename: 'group.jpg',
  content_type: 'image/jpeg',
  file_size: 1000,
  width: 800,
  height: 600,
  status: 'ready',
  untagged_count: 0,
  version: 1,
  uploaded_at: '2026-12-30T10:00:00Z',
  updated_at: '2026-12-30T10:00:00Z',
  faces: [
    {
      face_id: 'fac_1',
      bbox: { x: 0.1, y: 0.1, w: 0.2, h: 0.3 },
      confidence: 0.95,
      source: 'detected',
      status: 'tagged',
      person_id: 'per_1',
      person_name: 'Mary',
      person_name_normalized: 'mary',
      updated_at: '2026-12-30T10:00:00Z',
    },
  ],
}

describe('PhotoLightbox tag editing and removal', () => {
  it('supports inline editing and removing a tag', async () => {
    vi.spyOn(photosApi, 'get').mockResolvedValue(samplePhoto)
    vi.spyOn(searchApi, 'autocompletePeople').mockResolvedValue({ items: [] })
    const tagSpy = vi.spyOn(photosApi, 'tagFace').mockResolvedValueOnce({
      ...samplePhoto,
      faces: [{ ...samplePhoto.faces[0], person_name: 'Mary Jane', person_name_normalized: 'mary jane' }],
    })
    const removeSpy = vi.spyOn(photosApi, 'deleteOrResetFace').mockResolvedValueOnce({
      ...samplePhoto,
      status: 'needs_tagging',
      untagged_count: 1,
      faces: [{ ...samplePhoto.faces[0], status: 'untagged', person_id: undefined, person_name: undefined }],
    })

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const user = userEvent.setup()

    render(
      <QueryClientProvider client={qc}>
        <PhotoLightbox photoId="pho_1" onClose={vi.fn()} />
      </QueryClientProvider>,
    )

    await waitFor(() => expect(screen.getByLabelText('Edit tag for Mary')).toBeInTheDocument())
    await user.click(screen.getByLabelText('Edit tag for Mary'))

    const input = screen.getByLabelText('Person name')
    expect(input).toHaveValue('Mary')
    await user.clear(input)
    await user.type(input, 'Mary Jane')
    await user.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(tagSpy).toHaveBeenCalledWith('pho_1', 'fac_1', { action: 'tag', name: 'Mary Jane' }),
    )

    await waitFor(() => expect(screen.getByLabelText('Remove tag for Mary Jane')).toBeInTheDocument())
    await user.click(screen.getByLabelText('Remove tag for Mary Jane'))

    await waitFor(() => expect(removeSpy).toHaveBeenCalledWith('pho_1', 'fac_1'))
  })
})
