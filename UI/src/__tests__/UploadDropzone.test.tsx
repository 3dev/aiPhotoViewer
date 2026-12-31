import React from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  MAX_BATCH_BYTES,
  MAX_BATCH_FILES,
  UploadDropzone,
  chunkFilesForUpload,
} from '@/components/UploadDropzone'
import { photosApi } from '@/api/photos'
import type { PhotoSummaryDTO } from '@/types/api'

function makeFile(name: string, bytes = 1024, type = 'image/jpeg'): File {
  const file = new File(['x'], name, { type })
  Object.defineProperty(file, 'size', { value: bytes })
  return file
}

function makeSummary(name: string): PhotoSummaryDTO {
  return {
    id: `pho_${name}`,
    original_filename: name,
    width: 800,
    height: 600,
    status: 'scanning',
    face_count: 0,
    untagged_count: 0,
    tagged_names: [],
    uploaded_at: '2026-12-31T15:00:00Z',
  }
}

function renderWithQC(ui: React.ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const invalidateSpy = vi.spyOn(qc, 'invalidateQueries')
  return { qc, invalidateSpy, ...render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>) }
}

describe('chunkFilesForUpload', () => {
  it('splits small files by maxBatchFiles', () => {
    const files = Array.from({ length: 25 }, (_, i) => makeFile(`img_${i}.jpg`, 1000))
    const chunks = chunkFilesForUpload(files)
    expect(chunks.map((c) => c.length)).toEqual([10, 10, 5])
  })

  it('splits large files by maxBatchBytes', () => {
    const mb = 1024 * 1024
    const files = Array.from({ length: 5 }, (_, i) => makeFile(`big_${i}.jpg`, 18 * mb))
    const chunks = chunkFilesForUpload(files)
    expect(chunks.map((c) => c.length)).toEqual([2, 2, 1])
  })

  it('chunks 250 ~4.7 MB files safely within count and byte limits in order', () => {
    const files = Array.from({ length: 250 }, (_, i) =>
      makeFile(`pic_${i}.jpg`, Math.round(4.7 * 1024 * 1024)),
    )
    const chunks = chunkFilesForUpload(files)
    expect(chunks.length).toBeGreaterThan(20)
    chunks.forEach((chunk) => {
      expect(chunk.length).toBeLessThanOrEqual(MAX_BATCH_FILES)
      const totalBytes = chunk.reduce((sum, f) => sum + f.size, 0)
      expect(totalBytes).toBeLessThanOrEqual(MAX_BATCH_BYTES)
    })
    expect(chunks.flat().map((f) => f.name)).toEqual(files.map((f) => f.name))
  })
})

describe('UploadDropzone', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('uploads 25 files sequentially in 3 batches and closes on completion', async () => {
    const uploadSpy = vi.spyOn(photosApi, 'uploadBatch').mockImplementation(async (batch) => ({
      uploaded: batch.map((f) => makeSummary(f.name)),
      rejected: [],
    }))
    const onOpenChange = vi.fn()
    const { container, invalidateSpy } = renderWithQC(
      <UploadDropzone open onOpenChange={onOpenChange} />,
    )

    const input = document.body.querySelector('input[type="file"]') as HTMLInputElement
    expect(input).not.toBeNull()
    const files = Array.from({ length: 25 }, (_, i) => makeFile(`p_${i}.jpg`, 1000))
    fireEvent.change(input, { target: { files } })

    expect(screen.getByText(/25 files/)).toBeInTheDocument()
    expect(screen.getByText(/3 batches/)).toBeInTheDocument()
    expect(container).toBeTruthy()

    fireEvent.click(screen.getByRole('button', { name: 'Upload 25 Photos' }))

    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false))
    expect(uploadSpy).toHaveBeenCalledTimes(3)
    expect(uploadSpy.mock.calls.map((c) => c[0].length)).toEqual([10, 10, 5])
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['photos'] })
  })

  it('keeps failed and remaining files selected when a mid-upload batch fails', async () => {
    let callCount = 0
    vi.spyOn(photosApi, 'uploadBatch').mockImplementation(async (batch) => {
      callCount++
      if (callCount === 2) {
        throw new Error('network hiccup')
      }
      return {
        uploaded: batch.map((f) => makeSummary(f.name)),
        rejected: [],
      }
    })
    const onOpenChange = vi.fn()
    renderWithQC(<UploadDropzone open onOpenChange={onOpenChange} />)

    const input = document.body.querySelector('input[type="file"]') as HTMLInputElement
    const files = Array.from({ length: 25 }, (_, i) => makeFile(`r_${i}.jpg`, 1000))
    fireEvent.change(input, { target: { files } })

    fireEvent.click(screen.getByRole('button', { name: 'Upload 25 Photos' }))

    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Upload 15 Photos' })).toBeInTheDocument(),
    )
    expect(callCount).toBe(2)
    expect(onOpenChange).not.toHaveBeenCalled()
    expect(screen.getByText(/15 files/)).toBeInTheDocument()
  })
})
