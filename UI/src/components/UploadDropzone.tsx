import React, { useId, useMemo, useRef, useState } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import { useQueryClient } from '@tanstack/react-query'
import { AlertCircle, CheckCircle2, Loader2, Upload, X } from 'lucide-react'
import { toast } from 'sonner'
import { photosApi } from '@/api/photos'
import { Button } from './ui/button'
import { cn } from '@/lib/utils'

const MAX_BYTES = 20 * 1024 * 1024
const ALLOWED_TYPES = new Set(['image/jpeg', 'image/png', 'image/webp'])

export const MAX_BATCH_FILES = 10
export const MAX_BATCH_BYTES = 50 * 1024 * 1024

export function chunkFilesForUpload(
  files: File[],
  maxBatchFiles = MAX_BATCH_FILES,
  maxBatchBytes = MAX_BATCH_BYTES,
): File[][] {
  const chunks: File[][] = []
  let current: File[] = []
  let currentBytes = 0

  for (const file of files) {
    if (
      current.length > 0 &&
      (current.length >= maxBatchFiles || currentBytes + file.size > maxBatchBytes)
    ) {
      chunks.push(current)
      current = []
      currentBytes = 0
    }
    current.push(file)
    currentBytes += file.size
  }
  if (current.length > 0) {
    chunks.push(current)
  }
  return chunks
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

interface UploadProgress {
  completedFiles: number
  totalFiles: number
  currentBatch: number
  totalBatches: number
  uploadedCount: number
  rejectedCount: number
}

interface UploadDropzoneProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function UploadDropzone({ open, onOpenChange }: UploadDropzoneProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const abortRef = useRef<AbortController | null>(null)
  const progressId = useId()
  const queryClient = useQueryClient()
  const [dragging, setDragging] = useState(false)
  const [selected, setSelected] = useState<File[]>([])
  const [localErrors, setLocalErrors] = useState<{ name: string; reason: string }[]>([])
  const [isUploading, setIsUploading] = useState(false)
  const [progress, setProgress] = useState<UploadProgress | null>(null)

  const totalBytes = useMemo(
    () => selected.reduce((sum, f) => sum + f.size, 0),
    [selected],
  )
  const plannedBatchCount = useMemo(
    () => chunkFilesForUpload(selected).length,
    [selected],
  )

  const addFiles = (files: FileList | File[]) => {
    if (isUploading) return
    const ok: File[] = []
    const errs: { name: string; reason: string }[] = []
    Array.from(files).forEach((file) => {
      if (!ALLOWED_TYPES.has(file.type)) {
        errs.push({ name: file.name, reason: 'Only JPEG, PNG, or WebP supported' })
      } else if (file.size > MAX_BYTES) {
        errs.push({ name: file.name, reason: 'Exceeds 20 MB limit' })
      } else {
        ok.push(file)
      }
    })
    setSelected((prev) => [...prev, ...ok])
    setLocalErrors((prev) => [...prev, ...errs])
  }

  const handleUpload = async () => {
    if (selected.length === 0 || isUploading) return
    const chunks = chunkFilesForUpload(selected)
    const totalFiles = selected.length
    const controller = new AbortController()
    abortRef.current = controller

    let completedFiles = 0
    let uploadedCount = 0
    let rejectedCount = 0

    setIsUploading(true)
    setProgress({
      completedFiles: 0,
      totalFiles,
      currentBatch: 1,
      totalBatches: chunks.length,
      uploadedCount: 0,
      rejectedCount: 0,
    })

    try {
      for (let i = 0; i < chunks.length; i++) {
        const chunk = chunks[i]
        setProgress({
          completedFiles,
          totalFiles,
          currentBatch: i + 1,
          totalBatches: chunks.length,
          uploadedCount,
          rejectedCount,
        })

        try {
          const res = await photosApi.uploadBatch(chunk, controller.signal)
          completedFiles += chunk.length
          uploadedCount += res.uploaded.length
          rejectedCount += res.rejected.length
          setProgress({
            completedFiles,
            totalFiles,
            currentBatch: i + 1,
            totalBatches: chunks.length,
            uploadedCount,
            rejectedCount,
          })
          queryClient.invalidateQueries({ queryKey: ['photos'] })
        } catch (err) {
          const remaining = chunks.slice(i).flat()
          setSelected(remaining)
          if (err instanceof DOMException && err.name === 'AbortError') {
            toast.info(
              `Upload cancelled. Uploaded ${uploadedCount} photo${uploadedCount === 1 ? '' : 's'}; ${remaining.length} remaining.`,
            )
          } else {
            const msg = err instanceof Error ? err.message : 'Upload failed'
            const prefix =
              uploadedCount > 0
                ? `Uploaded ${uploadedCount} photo${uploadedCount === 1 ? '' : 's'}, stopped with ${remaining.length} remaining: `
                : ''
            toast.error(`${prefix}${msg}`)
          }
          return
        }
      }

      if (uploadedCount > 0) {
        toast.success(
          `Uploaded ${uploadedCount} photo${uploadedCount === 1 ? '' : 's'} — scanning for faces…`,
        )
      }
      if (rejectedCount > 0) {
        toast.warning(`${rejectedCount} file(s) rejected by server`)
      }
      setSelected([])
      setLocalErrors([])
      onOpenChange(false)
    } finally {
      abortRef.current = null
      setIsUploading(false)
      setProgress(null)
    }
  }

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault()
    setDragging(false)
    if (isUploading) return
    if (e.dataTransfer.files?.length) {
      addFiles(e.dataTransfer.files)
    }
  }

  const handleCancelOrClose = () => {
    if (isUploading) {
      abortRef.current?.abort()
      return
    }
    onOpenChange(false)
  }

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && isUploading) return
        onOpenChange(nextOpen)
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm" />
        <Dialog.Content
          onInteractOutside={(e) => {
            if (isUploading) e.preventDefault()
          }}
          onEscapeKeyDown={(e) => {
            if (isUploading) e.preventDefault()
          }}
          className="fixed left-1/2 top-1/2 z-50 w-full max-w-lg -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-zinc-800 bg-zinc-950 p-6 shadow-2xl"
        >
          <div className="mb-4 flex items-center justify-between">
            <div>
              <Dialog.Title className="text-lg font-semibold text-white">
                Upload Photos
              </Dialog.Title>
              <Dialog.Description className="text-xs text-zinc-400">
                JPEG, PNG, or WebP up to 20 MB each. Large selections upload in batches automatically.
              </Dialog.Description>
            </div>
            <Dialog.Close asChild>
              <button
                type="button"
                disabled={isUploading}
                aria-label="Close upload dialog"
                className="rounded-lg p-1.5 text-zinc-400 hover:bg-zinc-800 hover:text-white disabled:cursor-not-allowed disabled:opacity-40 cursor-pointer"
              >
                <X className="h-4 w-4" />
              </button>
            </Dialog.Close>
          </div>

          <div
            onDragOver={(e) => {
              e.preventDefault()
              if (!isUploading) setDragging(true)
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={handleDrop}
            onClick={() => {
              if (!isUploading) inputRef.current?.click()
            }}
            className={cn(
              'flex flex-col items-center justify-center rounded-xl border-2 border-dashed p-10 text-center transition-colors',
              isUploading
                ? 'cursor-not-allowed border-zinc-800 bg-zinc-900/20 opacity-60'
                : dragging
                  ? 'cursor-pointer border-indigo-400 bg-indigo-500/10'
                  : 'cursor-pointer border-zinc-700 bg-zinc-900/40 hover:border-zinc-500',
            )}
          >
            <Upload className="mb-3 h-8 w-8 text-indigo-400" />
            <p className="text-sm font-medium text-zinc-200">
              Drag &amp; drop photos here, or click to select
            </p>
            <p className="mt-1 text-xs text-zinc-500">Batch upload multiple files at once</p>
            <input
              ref={inputRef}
              type="file"
              accept="image/jpeg,image/png,image/webp"
              multiple
              disabled={isUploading}
              className="hidden"
              onChange={(e) => {
                if (e.target.files?.length) addFiles(e.target.files)
                e.target.value = ''
              }}
            />
          </div>

          {selected.length > 0 && (
            <div className="mt-4">
              <div className="mb-2 flex items-center justify-between text-xs text-zinc-400">
                <span>
                  {selected.length} file{selected.length === 1 ? '' : 's'} • {formatBytes(totalBytes)}
                  {plannedBatchCount > 1 ? ` • ${plannedBatchCount} batches` : ''}
                </span>
                {!isUploading && (
                  <button
                    type="button"
                    onClick={() => {
                      setSelected([])
                      setLocalErrors([])
                    }}
                    className="text-zinc-400 hover:text-white cursor-pointer"
                  >
                    Clear all
                  </button>
                )}
              </div>

              <div className="max-h-40 space-y-1.5 overflow-y-auto pr-1">
                {selected.map((file, idx) => (
                  <div
                    key={`${file.name}-${idx}`}
                    className="flex items-center justify-between rounded-lg bg-zinc-900 px-3 py-2 text-xs"
                  >
                    <span className="flex items-center gap-2 truncate text-zinc-200">
                      <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-emerald-400" />
                      <span className="truncate">{file.name}</span>
                    </span>
                    <button
                      type="button"
                      disabled={isUploading}
                      onClick={() => setSelected((prev) => prev.filter((_, i) => i !== idx))}
                      className="ml-2 text-zinc-500 hover:text-white disabled:cursor-not-allowed disabled:opacity-40 cursor-pointer"
                      aria-label={`Remove ${file.name}`}
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            </div>
          )}

          {isUploading && progress && (
            <div className="mt-4 space-y-1.5">
              <div className="flex items-center justify-between text-xs text-zinc-300">
                <label htmlFor={progressId}>Uploading photos…</label>
                <span role="status" aria-live="polite" className="tabular-nums text-zinc-400">
                  Batch {progress.currentBatch} of {progress.totalBatches} • {progress.completedFiles} / {progress.totalFiles} photos
                </span>
              </div>
              <progress
                id={progressId}
                max={progress.totalFiles}
                value={progress.completedFiles}
                className="upload-progress h-2 w-full"
              />
            </div>
          )}

          {localErrors.length > 0 && (
            <div className="mt-3 max-h-32 space-y-1 overflow-y-auto rounded-lg border border-red-500/30 bg-red-500/10 p-3 text-xs text-red-300">
              {localErrors.map((err, i) => (
                <div key={i} className="flex items-center gap-2">
                  <AlertCircle className="h-3.5 w-3.5 shrink-0" />
                  <span className="truncate">
                    <strong>{err.name}:</strong> {err.reason}
                  </span>
                </div>
              ))}
            </div>
          )}

          <div className="mt-5 flex justify-end gap-2">
            <Button variant="ghost" onClick={handleCancelOrClose}>
              Cancel
            </Button>
            <Button
              disabled={selected.length === 0 || isUploading}
              onClick={handleUpload}
            >
              {isUploading ? (
                <>
                  <Loader2 className="h-4 w-4 animate-spin" />
                  Uploading…
                </>
              ) : (
                `Upload ${selected.length || ''} Photo${selected.length === 1 ? '' : 's'}`
              )}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
