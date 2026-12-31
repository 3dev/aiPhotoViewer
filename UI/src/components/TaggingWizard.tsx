import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  PlusSquare,
  SkipForward,
  Sparkles,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { photosApi } from '@/api/photos'
import type { BBox, Photo } from '@/types/api'
import { FaceBoxOverlay } from './FaceBoxOverlay'
import { FaceCropPreview } from './FaceCropPreview'
import { PersonCombobox } from './PersonCombobox'
import { Button } from './ui/button'
import { Badge } from './ui/badge'

interface TaggingWizardProps {
  photo: Photo
  queueIndex?: number
  queueTotal?: number
  onNextPhoto?: () => void
  onDone?: () => void
}

export function TaggingWizard({
  photo,
  queueIndex = 0,
  queueTotal = 1,
  onNextPhoto,
  onDone,
}: TaggingWizardProps) {
  const queryClient = useQueryClient()
  const [activeFaceId, setActiveFaceId] = useState<string | null>(null)
  const [nameInput, setNameInput] = useState('')
  const [drawMode, setDrawMode] = useState(false)

  // Always pick the first untagged face when photo changes or active face disappears.
  useEffect(() => {
    const firstUntagged = photo.faces.find((f) => f.status === 'untagged')
    const currentExists = activeFaceId && photo.faces.some((f) => f.face_id === activeFaceId)
    if (!currentExists) {
      const target = firstUntagged ?? photo.faces[0] ?? null
      setActiveFaceId(target?.face_id ?? null)
      setNameInput(
        target?.person_name ?? target?.suggested_person?.person_name ?? '',
      )
    }
  }, [photo, activeFaceId])

  const activeIdx = photo.faces.findIndex((f) => f.face_id === activeFaceId)
  const activeFace = activeIdx >= 0 ? photo.faces[activeIdx] : null

  const invalidate = (updated: Photo) => {
    queryClient.setQueryData(['photo', updated.id], updated)
    queryClient.invalidateQueries({ queryKey: ['photos'] })
    queryClient.invalidateQueries({ queryKey: ['people'] })
    queryClient.invalidateQueries({ queryKey: ['search'] })
  }

  const advanceToNextFace = (updated: Photo, fromFaceId: string) => {
    const nextUntagged = updated.faces.find(
      (f) => f.status === 'untagged' && f.face_id !== fromFaceId,
    )
    if (nextUntagged) {
      setActiveFaceId(nextUntagged.face_id)
      setNameInput(nextUntagged.suggested_person?.person_name ?? '')
    } else {
      setNameInput('')
      toast.success(`All faces handled in ${updated.original_filename}`)
    }
  }

  const tagMutation = useMutation({
    mutationFn: ({ faceId, action, name }: { faceId: string; action: 'tag' | 'ignore'; name?: string }) =>
      photosApi.tagFace(photo.id, faceId, { action, name }),
    onSuccess: (updated, vars) => {
      invalidate(updated)
      advanceToNextFace(updated, vars.faceId)
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const manualFaceMutation = useMutation({
    mutationFn: (bbox: BBox) => photosApi.addManualFace(photo.id, { bbox }),
    onSuccess: (updated) => {
      invalidate(updated)
      setDrawMode(false)
      const newest = updated.faces[updated.faces.length - 1]
      if (newest) {
        setActiveFaceId(newest.face_id)
        setNameInput('')
      }
      toast.success('Added manual face box — enter a name below')
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const deleteFaceMutation = useMutation({
    mutationFn: (faceId: string) => photosApi.deleteOrResetFace(photo.id, faceId),
    onSuccess: (updated) => {
      invalidate(updated)
      toast.info('Face updated')
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const selectFace = (faceId: string) => {
    const found = photo.faces.find((f) => f.face_id === faceId)
    setActiveFaceId(faceId)
    setNameInput(found?.person_name ?? found?.suggested_person?.person_name ?? '')
  }

  const goPrev = () => {
    if (photo.faces.length === 0) return
    const nextIdx = activeIdx <= 0 ? photo.faces.length - 1 : activeIdx - 1
    selectFace(photo.faces[nextIdx].face_id)
  }

  const goNext = () => {
    if (photo.faces.length === 0) return
    const nextIdx = (activeIdx + 1) % photo.faces.length
    selectFace(photo.faces[nextIdx].face_id)
  }

  const imageUrl = photosApi.originalUrl(photo.id)
  const untaggedRemaining = photo.faces.filter((f) => f.status === 'untagged').length

  return (
    <div className="grid gap-6 lg:grid-cols-[1fr_360px]">
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-sm text-zinc-300">
            {queueTotal > 1 && (
              <Badge variant="default">
                Photo {queueIndex + 1} of {queueTotal}
              </Badge>
            )}
            <span className="font-medium text-white">{photo.original_filename}</span>
            <span className="text-zinc-500">
              • {photo.faces.length} face{photo.faces.length === 1 ? '' : 's'}
            </span>
          </div>
          <Button
            size="sm"
            variant={drawMode ? 'default' : 'outline'}
            onClick={() => setDrawMode((v) => !v)}
          >
            <PlusSquare className="h-3.5 w-3.5" />
            {drawMode ? 'Drag on photo to add face…' : 'Draw missed face'}
          </Button>
        </div>

        <div className="relative mx-auto flex max-h-[70vh] w-fit items-center justify-center overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-900">
          <div className="relative inline-block">
            <img
              src={imageUrl}
              alt={photo.original_filename}
              className="block max-h-[68vh] w-auto max-w-full object-contain"
            />
            <FaceBoxOverlay
              faces={photo.faces}
              activeFaceId={activeFace?.face_id}
              drawMode={drawMode}
              onSelectFace={selectFace}
              onDrawComplete={(bbox) => manualFaceMutation.mutate(bbox)}
            />
          </div>
        </div>
      </div>

      <div className="flex flex-col justify-between rounded-2xl border border-zinc-800 bg-zinc-900/60 p-5">
        {activeFace ? (
          <div className="space-y-5">
            <div className="flex items-center justify-between">
              <div>
                <h2 className="text-base font-semibold text-white">
                  Face {activeIdx + 1} of {photo.faces.length}
                </h2>
                <p className="text-xs text-zinc-400">
                  {activeFace.source === 'manual' ? 'Manually drawn box' : 'Auto-detected face'} •{' '}
                  <span className="capitalize">{activeFace.status}</span>
                </p>
              </div>
              <div className="flex items-center gap-1">
                <Button size="icon" variant="ghost" onClick={goPrev} aria-label="Previous face">
                  <ChevronLeft className="h-4 w-4" />
                </Button>
                <Button size="icon" variant="ghost" onClick={goNext} aria-label="Next face">
                  <ChevronRight className="h-4 w-4" />
                </Button>
              </div>
            </div>

            <div className="flex justify-center">
              <FaceCropPreview imageUrl={imageUrl} bbox={activeFace.bbox} size={160} />
            </div>

            <div className="space-y-2">
              {activeFace.status === 'untagged' && activeFace.suggested_person && (
                <div className="flex items-center justify-between gap-2 rounded-xl border border-indigo-500/40 bg-indigo-500/10 px-3 py-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5 text-xs font-medium text-indigo-300">
                      <Sparkles className="h-3.5 w-3.5 shrink-0" />
                      <span className="truncate">
                        Suggested: <strong className="text-white">{activeFace.suggested_person.person_name}</strong>
                      </span>
                    </div>
                    <p className="text-[11px] text-indigo-200/75">
                      {Math.round(activeFace.suggested_person.score * 100)}% match
                    </p>
                  </div>
                  <div className="flex shrink-0 items-center gap-1">
                    <Button
                      size="sm"
                      disabled={tagMutation.isPending}
                      onClick={() =>
                        tagMutation.mutate({
                          faceId: activeFace.face_id,
                          action: 'tag',
                          name: activeFace.suggested_person!.person_name,
                        })
                      }
                    >
                      Accept
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-xs text-zinc-300"
                      onClick={() => setNameInput('')}
                    >
                      Not them
                    </Button>
                  </div>
                </div>
              )}
              <label className="text-xs font-medium text-zinc-300">
                Who is this?
              </label>
              <PersonCombobox
                value={nameInput}
                onChange={setNameInput}
                disabled={tagMutation.isPending}
                onSubmitName={(name) =>
                  tagMutation.mutate({ faceId: activeFace.face_id, action: 'tag', name })
                }
              />
              <p className="text-[11px] text-zinc-500">
                Press <kbd className="rounded bg-zinc-800 px-1 py-0.5 text-zinc-300">Enter</kbd> to
                save and jump to the next untagged face.
              </p>
            </div>

            <div className="flex flex-wrap gap-2">
              <Button
                className="flex-1"
                disabled={!nameInput.trim() || tagMutation.isPending}
                onClick={() =>
                  tagMutation.mutate({
                    faceId: activeFace.face_id,
                    action: 'tag',
                    name: nameInput.trim(),
                  })
                }
              >
                Save Name
              </Button>
              <Button
                variant="secondary"
                disabled={tagMutation.isPending}
                onClick={() =>
                  tagMutation.mutate({ faceId: activeFace.face_id, action: 'ignore' })
                }
              >
                <SkipForward className="h-4 w-4" />
                Skip / Ignore
              </Button>
            </div>

            {activeFace.source === 'manual' && (
              <Button
                size="sm"
                variant="ghost"
                className="w-full text-red-400 hover:bg-red-500/10 hover:text-red-300"
                onClick={() => deleteFaceMutation.mutate(activeFace.face_id)}
              >
                <Trash2 className="h-3.5 w-3.5" />
                Remove manual box
              </Button>
            )}
          </div>
        ) : (
          <div className="flex flex-1 flex-col items-center justify-center py-8 text-center">
            <CheckCircle2 className="mb-3 h-10 w-10 text-emerald-400" />
            <h3 className="text-base font-semibold text-white">No faces to tag</h3>
            <p className="mt-1 text-xs text-zinc-400">
              Use &ldquo;Draw missed face&rdquo; above if the detector missed someone.
            </p>
          </div>
        )}

        <div className="mt-6 border-t border-zinc-800 pt-4">
          <div className="mb-3 flex items-center justify-between text-xs text-zinc-400">
            <span>Untagged remaining</span>
            <Badge variant={untaggedRemaining > 0 ? 'warning' : 'success'}>
              {untaggedRemaining}
            </Badge>
          </div>
          {onNextPhoto && queueIndex + 1 < queueTotal ? (
            <Button variant="outline" className="w-full" onClick={onNextPhoto}>
              Finish &amp; Next Photo
              <ChevronRight className="h-4 w-4" />
            </Button>
          ) : (
            onDone && (
              <Button
                variant={untaggedRemaining === 0 ? 'default' : 'outline'}
                className="w-full"
                onClick={onDone}
              >
                Done Tagging
              </Button>
            )
          )}
        </div>
      </div>
    </div>
  )
}
