import { describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { TaggingWizard } from '@/components/TaggingWizard'
import { photosApi } from '@/api/photos'
import { searchApi } from '@/api/search'
import type { Photo } from '@/types/api'

const samplePhoto: Photo = {
  id: 'pho_1',
  original_filename: 'friends.jpg',
  content_type: 'image/jpeg',
  file_size: 1000,
  width: 800,
  height: 600,
  status: 'needs_tagging',
  untagged_count: 2,
  version: 1,
  uploaded_at: '2026-12-30T10:00:00Z',
  updated_at: '2026-12-30T10:00:00Z',
  faces: [
    {
      face_id: 'fac_1',
      bbox: { x: 0.1, y: 0.1, w: 0.2, h: 0.3 },
      confidence: 0.95,
      source: 'detected',
      status: 'untagged',
      updated_at: '2026-12-30T10:00:00Z',
    },
    {
      face_id: 'fac_2',
      bbox: { x: 0.5, y: 0.1, w: 0.2, h: 0.3 },
      confidence: 0.92,
      source: 'detected',
      status: 'untagged',
      updated_at: '2026-12-30T10:00:00Z',
    },
  ],
}

describe('TaggingWizard', () => {
  it('saves face name on Enter and allows skipping a face', async () => {
    vi.spyOn(searchApi, 'autocompletePeople').mockResolvedValue({ items: [] })
    const tagSpy = vi.spyOn(photosApi, 'tagFace').mockResolvedValueOnce({
      ...samplePhoto,
      untagged_count: 1,
      faces: [
        { ...samplePhoto.faces[0], status: 'tagged', person_name: 'Mary', person_name_normalized: 'mary' },
        samplePhoto.faces[1],
      ],
    })

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const user = userEvent.setup()

    render(
      <QueryClientProvider client={qc}>
        <TaggingWizard photo={samplePhoto} />
      </QueryClientProvider>,
    )

    expect(screen.getByText('Face 1 of 2')).toBeInTheDocument()
    const input = screen.getByLabelText('Person name')
    await user.type(input, 'Mary{Enter}')

    await waitFor(() =>
      expect(tagSpy).toHaveBeenCalledWith('pho_1', 'fac_1', { action: 'tag', name: 'Mary' }),
    )

    tagSpy.mockResolvedValueOnce({
      ...samplePhoto,
      untagged_count: 0,
      status: 'ready',
      faces: [
        { ...samplePhoto.faces[0], status: 'ignored' },
        samplePhoto.faces[1],
      ],
    })

    await waitFor(() =>
      expect(screen.getByText('Face 2 of 2')).toBeInTheDocument(),
    )

    await user.click(screen.getByRole('button', { name: /Skip \/ Ignore/i }))
    await waitFor(() =>
      expect(tagSpy).toHaveBeenCalledWith('pho_1', 'fac_2', { action: 'ignore', name: undefined }),
    )
  })

  it('pre-fills and accepts a visual face suggestion', async () => {
    vi.spyOn(searchApi, 'autocompletePeople').mockResolvedValue({ items: [] })
    const suggestedPhoto: Photo = {
      ...samplePhoto,
      faces: [
        {
          ...samplePhoto.faces[0],
          suggested_person: { person_id: 'per_elena', person_name: 'Elena', score: 0.86 },
        },
      ],
      untagged_count: 1,
    }
    const tagSpy = vi.spyOn(photosApi, 'tagFace').mockResolvedValueOnce({
      ...suggestedPhoto,
      status: 'ready',
      untagged_count: 0,
      faces: [{ ...suggestedPhoto.faces[0], status: 'tagged', person_name: 'Elena', suggested_person: null }],
    })

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const user = userEvent.setup()
    render(
      <QueryClientProvider client={qc}>
        <TaggingWizard photo={suggestedPhoto} />
      </QueryClientProvider>,
    )

    expect(screen.getByText(/86% match/i)).toBeInTheDocument()
    expect(screen.getByLabelText('Person name')).toHaveValue('Elena')
    await user.click(screen.getByRole('button', { name: 'Accept' }))
    await waitFor(() =>
      expect(tagSpy).toHaveBeenCalledWith('pho_1', 'fac_1', { action: 'tag', name: 'Elena' }),
    )
  })
})
