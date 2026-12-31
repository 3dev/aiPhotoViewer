import React, { useRef, useState } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AlertCircle, CheckCircle2, Loader2, Upload, X } from 'lucide-react'
import { toast } from 'sonner'
import { photosApi } from '@/api/photos'
import { Button } from './ui/button'
import { cn } from '@/lib/utils'

const MAX_BYTES = 20 * 1024 * 1024
const ALLOWED_TYPES = new Set(['image/jpeg', 'image/png', 'image/webp'])

interface UploadDropzoneProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function UploadDropzone({ open, onOpenChange }: UploadDropzoneProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const queryClient = useQueryClient()
  const [dragging, setDragging] = useState(false)
  const [selected, setSelected] = useState<File[]>([])
  const [localErrors, setLocalErrors] = useState<{ name: string; reason: string }[]>([])

  const addFiles = (files: FileList | File[]) => {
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

  const uploadMutation = useMutation({
    mutationFn: (files: File[]) => photosApi.uploadBatch(files),
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: ['photos'] })
      if (res.uploaded.length > 0) {
        toast.success(
          `Uploaded ${res.uploaded.length} photo${res.uploaded.length === 1 ? '' : 's'} — scanning for faces…`,
        )
      }
      if (res.rejected.length > 0) {
        toast.warning(`${res.rejected.length} file(s) rejected by server`)
      }
      setSelected([])
      setLocalErrors([])
      onOpenChange(false)
    },
    onError: (err: Error) => {
      toast.error(err.message || 'Upload failed')
    },
  })

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault()
    setDragging(false)
    if (e.dataTransfer.files?.length) {
      addFiles(e.dataTransfer.files)
    }
  }

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm" />
        <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-full max-w-lg -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-zinc-800 bg-zinc-950 p-6 shadow-2xl">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <Dialog.Title className="text-lg font-semibold text-white">
                Upload Photos
              </Dialog.Title>
              <Dialog.Description className="text-xs text-zinc-400">
                JPEG, PNG, or WebP up to 20 MB each. Faces are detected automatically.
              </Dialog.Description>
            </div>
            <Dialog.Close asChild>
              <button
                type="button"
                aria-label="Close upload dialog"
                className="rounded-lg p-1.5 text-zinc-400 hover:bg-zinc-800 hover:text-white cursor-pointer"
              >
                <X className="h-4 w-4" />
              </button>
            </Dialog.Close>
          </div>

          <div
            onDragOver={(e) => {
              e.preventDefault()
              setDragging(true)
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={handleDrop}
            onClick={() => inputRef.current?.click()}
            className={cn(
              'flex cursor-pointer flex-col items-center justify-center rounded-xl border-2 border-dashed p-10 text-center transition-colors',
              dragging
                ? 'border-indigo-400 bg-indigo-500/10'
                : 'border-zinc-700 bg-zinc-900/40 hover:border-zinc-500',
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
              className="hidden"
              onChange={(e) => {
                if (e.target.files?.length) addFiles(e.target.files)
                e.target.value = ''
              }}
            />
          </div>

          {selected.length > 0 && (
            <div className="mt-4 max-h-40 space-y-1.5 overflow-y-auto pr-1">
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
                    onClick={() => setSelected((prev) => prev.filter((_, i) => i !== idx))}
                    className="ml-2 text-zinc-500 hover:text-white cursor-pointer"
                    aria-label={`Remove ${file.name}`}
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
              ))}
            </div>
          )}

          {localErrors.length > 0 && (
            <div className="mt-3 space-y-1 rounded-lg border border-red-500/30 bg-red-500/10 p-3 text-xs text-red-300">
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
            <Button variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button
              disabled={selected.length === 0 || uploadMutation.isPending}
              onClick={() => uploadMutation.mutate(selected)}
            >
              {uploadMutation.isPending ? (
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
