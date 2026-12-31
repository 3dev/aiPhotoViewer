import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { PhotoGrid } from '@/components/PhotoGrid'
import type { PhotoSummaryDTO } from '@/types/api'

const samplePhotos: PhotoSummaryDTO[] = [
  {
    id: 'pho_1',
    original_filename: 'sunset.jpg',
    width: 800,
    height: 600,
    status: 'ready',
    face_count: 1,
    untagged_count: 0,
    tagged_names: ['Mary'],
    uploaded_at: '2026-12-30T10:00:00Z',
  },
  {
    id: 'pho_2',
    original_filename: 'beach.jpg',
    width: 800,
    height: 600,
    status: 'ready',
    face_count: 1,
    untagged_count: 0,
    tagged_names: ['Paul'],
    uploaded_at: '2026-12-30T11:00:00Z',
  },
]

describe('PhotoGrid', () => {
  it('triggers onDeletePhoto without opening the lightbox', async () => {
    const onOpen = vi.fn()
    const onTag = vi.fn()
    const onDelete = vi.fn()
    const user = userEvent.setup()

    render(
      <PhotoGrid
        photos={samplePhotos}
        onOpenPhoto={onOpen}
        onTagPhoto={onTag}
        onDeletePhoto={onDelete}
      />,
    )

    await user.click(screen.getByLabelText('Delete sunset.jpg'))
    expect(onDelete).toHaveBeenCalledWith(samplePhotos[0])
    expect(onOpen).not.toHaveBeenCalled()
  })

  it('toggles selection in selectable mode without opening the lightbox', async () => {
    const onOpen = vi.fn()
    const onTag = vi.fn()
    const onToggle = vi.fn()
    const user = userEvent.setup()

    render(
      <PhotoGrid
        photos={samplePhotos}
        onOpenPhoto={onOpen}
        onTagPhoto={onTag}
        selectable
        selectedIds={new Set(['pho_1'])}
        onToggleSelect={onToggle}
      />,
    )

    expect(screen.getByLabelText('Select sunset.jpg')).toHaveAttribute('aria-pressed', 'true')
    await user.click(screen.getByLabelText('Select beach.jpg'))
    expect(onToggle).toHaveBeenCalledWith('pho_2')
    expect(onOpen).not.toHaveBeenCalled()
  })
})
