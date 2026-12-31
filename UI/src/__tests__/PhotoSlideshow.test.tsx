import React from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { PhotoSlideshow, computeNameWaveTiming } from '@/components/PhotoSlideshow'
import { photosApi } from '@/api/photos'
import type { Photo, PhotoSummaryDTO } from '@/types/api'

const samplePhotos: PhotoSummaryDTO[] = [
  {
    id: 'pho_1',
    original_filename: 'one.jpg',
    width: 800,
    height: 600,
    status: 'ready',
    face_count: 3,
    untagged_count: 0,
    tagged_names: ['Mary', 'Paul', 'John'],
    uploaded_at: '2026-12-30T10:00:00Z',
  },
  {
    id: 'pho_2',
    original_filename: 'two.jpg',
    width: 800,
    height: 600,
    status: 'ready',
    face_count: 1,
    untagged_count: 0,
    tagged_names: ['Elena'],
    uploaded_at: '2026-12-30T11:00:00Z',
  },
  {
    id: 'pho_3',
    original_filename: 'three.jpg',
    width: 800,
    height: 600,
    status: 'ready',
    face_count: 0,
    untagged_count: 0,
    tagged_names: [],
    uploaded_at: '2026-12-30T12:00:00Z',
  },
]

const photoDetails: Record<string, Photo> = {
  pho_1: {
    id: 'pho_1',
    original_filename: 'one.jpg',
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
        face_id: 'f1',
        bbox: { x: 0.1, y: 0.2, w: 0.2, h: 0.3 }, // centerX = 20%, below at top 50%
        confidence: 0.95,
        source: 'detected',
        status: 'tagged',
        person_id: 'p1',
        person_name: 'Mary',
        updated_at: '2026-12-30T10:00:00Z',
      },
      {
        face_id: 'f2',
        bbox: { x: 0.4, y: 0.2, w: 0.2, h: 0.3 }, // centerX = 50%, below at top 50%
        confidence: 0.95,
        source: 'detected',
        status: 'tagged',
        person_id: 'p2',
        person_name: 'Paul',
        updated_at: '2026-12-30T10:00:00Z',
      },
      {
        face_id: 'f3',
        bbox: { x: 0.7, y: 0.65, w: 0.2, h: 0.25 }, // centerX = 80%, near bottom -> above at bottom 35%
        confidence: 0.95,
        source: 'detected',
        status: 'tagged',
        person_id: 'p3',
        person_name: 'John',
        updated_at: '2026-12-30T10:00:00Z',
      },
    ],
  },
  pho_2: {
    id: 'pho_2',
    original_filename: 'two.jpg',
    content_type: 'image/jpeg',
    file_size: 1000,
    width: 800,
    height: 600,
    status: 'ready',
    untagged_count: 0,
    version: 1,
    uploaded_at: '2026-12-30T11:00:00Z',
    updated_at: '2026-12-30T11:00:00Z',
    faces: [
      {
        face_id: 'f4',
        bbox: { x: 0.4, y: 0.2, w: 0.2, h: 0.3 },
        confidence: 0.95,
        source: 'detected',
        status: 'tagged',
        person_id: 'p4',
        person_name: 'Elena',
        updated_at: '2026-12-30T11:00:00Z',
      },
    ],
  },
  pho_3: {
    id: 'pho_3',
    original_filename: 'three.jpg',
    content_type: 'image/jpeg',
    file_size: 1000,
    width: 800,
    height: 600,
    status: 'ready',
    untagged_count: 0,
    version: 1,
    uploaded_at: '2026-12-30T12:00:00Z',
    updated_at: '2026-12-30T12:00:00Z',
    faces: [],
  },
}

function renderWithQC(ui: React.ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>)
}

describe('computeNameWaveTiming', () => {
  it('overlaps at least 3 names with strict FIFO fade-out order', () => {
    const t = computeNameWaveTiming(3, 5000)
    expect(t.staggerMs).toBe(650)
    expect(t.nameDurationMs).toBeGreaterThanOrEqual(t.staggerMs * 4)
    expect(0 + t.nameDurationMs).toBeLessThan(t.staggerMs + t.nameDurationMs)
    expect(t.staggerMs + t.nameDurationMs).toBeLessThan(2 * t.staggerMs + t.nameDurationMs)
    expect(t.slideDurationMs).toBeGreaterThanOrEqual(2 * t.staggerMs + t.nameDurationMs)
  })
})

describe('PhotoSlideshow', () => {
  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('anchors each name card at its tagged coordinates without a face box in FIFO wave order', async () => {
    vi.spyOn(photosApi, 'get').mockImplementation((id) => Promise.resolve(photoDetails[id]))
    const onClose = vi.fn()
    renderWithQC(<PhotoSlideshow open photos={samplePhotos} onClose={onClose} />)

    await waitFor(() =>
      expect(screen.getAllByTestId('slideshow-name-card')[0].style.left).toBe('20%'),
    )
    expect(screen.queryByTestId('slideshow-face-halo')).toBeNull()

    const cards = screen.getAllByTestId('slideshow-name-card')
    expect(cards).toHaveLength(3)
    expect(cards[0]).toHaveTextContent('Mary')
    expect(cards[1]).toHaveTextContent('Paul')
    expect(cards[2]).toHaveTextContent('John')

    // Anchored at face horizontal centers (20%, 50%, 80%)
    expect(cards[0].style.left).toBe('20%')
    expect(cards[1].style.left).toBe('50%')
    expect(cards[2].style.left).toBe('80%')

    // Mary & Paul placed below face (top: 50%), John near bottom placed above face (bottom: 35%)
    expect(cards[0].style.top).toBe('50%')
    expect(cards[1].style.top).toBe('50%')
    expect(cards[2].style.bottom).toBe('35%')

    // Strictly staggered FIFO wave
    expect(cards[0].style.animationDelay).toBe('0ms')
    expect(cards[1].style.animationDelay).toBe('650ms')
    expect(cards[2].style.animationDelay).toBe('1300ms')
    expect(cards[0].style.animationDuration).toBe(cards[1].style.animationDuration)
    expect(cards[1].style.animationDuration).toBe(cards[2].style.animationDuration)

    // Luminous flare border active while playing
    const flares = screen.getAllByTestId('slideshow-name-flare')
    expect(flares).toHaveLength(3)
    flares.forEach((flare) => {
      expect(flare).toHaveClass('slideshow-name-flare')
      expect(flare).toHaveAttribute('data-paused', 'false')
    })

    fireEvent.click(screen.getByLabelText('Previous photo'))
    expect(screen.getByText('3 / 3')).toBeInTheDocument()
    expect(screen.getByText('No tagged people')).toBeInTheDocument()

    fireEvent.click(screen.getByLabelText('Close slideshow'))
    expect(onClose).toHaveBeenCalled()
  })

  it('auto-advances after the full name wave and respects pause and interval', () => {
    vi.spyOn(photosApi, 'get').mockImplementation(() => new Promise(() => {}))
    vi.useFakeTimers()
    renderWithQC(<PhotoSlideshow open photos={samplePhotos} onClose={vi.fn()} />)

    const timing = computeNameWaveTiming(3, 5000)
    act(() => {
      vi.advanceTimersByTime(timing.slideDurationMs - 1)
    })
    expect(screen.getByText('1 / 3')).toBeInTheDocument()

    act(() => {
      vi.advanceTimersByTime(1)
    })
    expect(screen.getByText('2 / 3')).toBeInTheDocument()
    expect(screen.getByText('Elena')).toBeInTheDocument()

    // Pause stops auto-advance and pauses flare border animation.
    fireEvent.keyDown(window, { key: ' ', code: 'Space' })
    expect(screen.getByLabelText('Play slideshow')).toBeInTheDocument()
    expect(screen.getByTestId('slideshow-name-flare')).toHaveAttribute('data-paused', 'true')
    act(() => {
      vi.advanceTimersByTime(10000)
    })
    expect(screen.getByText('2 / 3')).toBeInTheDocument()

    // Arrow keys navigate while paused.
    fireEvent.keyDown(window, { key: 'ArrowRight' })
    expect(screen.getByText('3 / 3')).toBeInTheDocument()
    fireEvent.keyDown(window, { key: 'ArrowLeft' })
    expect(screen.getByText('2 / 3')).toBeInTheDocument()

    // Change interval to 3s and resume.
    fireEvent.change(screen.getByLabelText('Slideshow interval'), { target: { value: '3000' } })
    fireEvent.keyDown(window, { key: ' ', code: 'Space' })
    act(() => {
      vi.advanceTimersByTime(3000)
    })
    expect(screen.getByText('3 / 3')).toBeInTheDocument()
  })
})
