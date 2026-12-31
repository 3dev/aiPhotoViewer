import { useState } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import * as AlertDialog from '@radix-ui/react-alert-dialog'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Eye,
  EyeOff,
  Pencil,
  PlusSquare,
  RotateCcw,
  SkipForward,
  Sparkles,
  Trash2,
  X,
} from 'lucide-react'
import { toast } from 'sonner'
import { photosApi } from '@/api/photos'
import type { BBox, Face, Photo } from '@/types/api'
import { FaceBoxOverlay } from './FaceBoxOverlay'
import { PersonCombobox } from './PersonCombobox'
import { Button } from './ui/button'
import { Badge } from './ui/badge'

interface PhotoLightboxProps {
  photoId: string | null
  onClose: () => void
  onOpenTagWizard?: (photoId: string) => void
}

export function PhotoLightbox({ photoId, onClose, onOpenTagWizard }: PhotoLightboxProps) {
  const queryClient = useQueryClient()
  const [showBoxes, setShowBoxes] = useState(true)
  const [drawMode, setDrawMode] = useState(false)
  const [selectedFaceId, setSelectedFaceId] = useState<string | null>(null)
  const [editName, setEditName] = useState('')
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false)

  const { data: photo, isLoading } = useQuery({
    queryKey: ['photo', photoId],
    queryFn: () => photosApi.get(photoId!),
    enabled: Boolean(photoId),
  })

  const refresh = (updated: Photo) => {
    queryClient.setQueryData(['photo', updated.id], updated)
    queryClient.invalidateQueries({ queryKey: ['photos'] })
    queryClient.invalidateQueries({ queryKey: ['search'] })
    queryClient.invalidateQueries({ queryKey: ['people'] })
  }

  const tagMutation = useMutation({
    mutationFn: ({ faceId, action, name }: { faceId: string; action: 'tag' | 'ignore'; name?: string }) =>
      photosApi.tagFace(photoId!, faceId, { action, name }),
    onSuccess: (updated, vars) => {
      refresh(updated)
      setSelectedFaceId(null)
      setEditName('')
      toast.success(vars.action === 'ignore' ? 'Tag ignored' : 'Updated face tag')
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const addBoxMutation = useMutation({
    mutationFn: (bbox: BBox) => photosApi.addManualFace(photoId!, { bbox }),
    onSuccess: (updated) => {
      refresh(updated)
      setDrawMode(false)
      const newest = updated.faces[updated.faces.length - 1]
      if (newest) {
        setSelectedFaceId(newest.face_id)
        setEditName('')
      }
      toast.success('Added face box')
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const resetMutation = useMutation({
    mutationFn: (face: Face) => photosApi.deleteOrResetFace(photoId!, face.face_id),
    onSuccess: (updated, face) => {
      refresh(updated)
      setSelectedFaceId(null)
      setEditName('')
      toast.info(face.source === 'manual' ? 'Face box deleted' : 'Tag removed')
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const deleteMutation = useMutation({
    mutationFn: () => photosApi.delete(photoId!),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['photos'] })
      queryClient.invalidateQueries({ queryKey: ['search'] })
      queryClient.invalidateQueries({ queryKey: ['people'] })
      toast.success('Photo deleted')
      setConfirmDeleteOpen(false)
      onClose()
    },
    onError: (err: Error) => toast.error(err.message),
  })

  const openEditor = (face: Face) => {
    setSelectedFaceId(face.face_id)
    setEditName(face.person_name ?? face.suggested_person?.person_name ?? '')
  }

  const selectedFace = photo?.faces.find((f) => f.face_id === selectedFaceId) ?? null

  return (
    <>
      <Dialog.Root open={Boolean(photoId)} onOpenChange={(o) => !o && onClose()}>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-50 bg-black/85 backdrop-blur-sm" />
          <Dialog.Content className="fixed inset-4 z-50 mx-auto flex max-w-6xl flex-col overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-950 shadow-2xl">
            <div className="flex items-center justify-between border-b border-zinc-800 px-5 py-3">
              <Dialog.Title className="truncate text-sm font-semibold text-white">
                {photo?.original_filename ?? 'Photo Details'}
              </Dialog.Title>
              <div className="flex items-center gap-2">
                <Button size="sm" variant="ghost" onClick={() => setShowBoxes((v) => !v)}>
                  {showBoxes ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                  {showBoxes ? 'Hide Boxes' : 'Show Boxes'}
                </Button>
                <Button
                  size="sm"
                  variant={drawMode ? 'default' : 'outline'}
                  onClick={() => {
                    setShowBoxes(true)
                    setDrawMode((v) => !v)
                  }}
                >
                  <PlusSquare className="h-4 w-4" />
                  {drawMode ? 'Drag box…' : 'Add Face'}
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  onClick={() => setConfirmDeleteOpen(true)}
                >
                  <Trash2 className="h-4 w-4" />
                  Delete
                </Button>
                <Dialog.Close asChild>
                  <Button size="icon" variant="ghost" aria-label="Close lightbox">
                    <X className="h-4 w-4" />
                  </Button>
                </Dialog.Close>
              </div>
            </div>

            {isLoading || !photo ? (
              <div className="flex flex-1 items-center justify-center text-sm text-zinc-400">
                Loading photo…
              </div>
            ) : (
              <div className="grid flex-1 overflow-hidden lg:grid-cols-[1fr_340px]">
                <div className="flex items-center justify-center overflow-auto bg-black/50 p-4">
                  <div className="relative inline-block">
                    <img
                      src={photosApi.originalUrl(photo.id)}
                      alt={photo.original_filename}
                      className="block max-h-[75vh] w-auto max-w-full object-contain"
                    />
                    {showBoxes && (
                      <FaceBoxOverlay
                        faces={photo.faces}
                        activeFaceId={selectedFaceId}
                        drawMode={drawMode}
                        onSelectFace={(fid) => {
                          const f = photo.faces.find((x) => x.face_id === fid)
                          if (f) openEditor(f)
                        }}
                        onDrawComplete={(bbox) => addBoxMutation.mutate(bbox)}
                      />
                    )}
                  </div>
                </div>

                <aside className="flex flex-col gap-4 overflow-y-auto border-l border-zinc-800 bg-zinc-900/50 p-4">
                  <div className="flex items-center justify-between">
                    <h3 className="text-sm font-semibold text-white">
                      People &amp; Faces ({photo.faces.length})
                    </h3>
                    {photo.untagged_count > 0 && onOpenTagWizard && (
                      <Button
                        size="sm"
                        variant="default"
                        onClick={() => {
                          onClose()
                          onOpenTagWizard(photo.id)
                        }}
                      >
                        Tag Wizard ({photo.untagged_count})
                      </Button>
                    )}
                  </div>

                  {selectedFace && (
                    <div className="space-y-2.5 rounded-xl border border-indigo-500/40 bg-zinc-950 p-3">
                      <div className="flex items-center justify-between text-xs">
                        <span className="font-medium text-indigo-300">Edit Tag</span>
                        <button
                          type="button"
                          onClick={() => setSelectedFaceId(null)}
                          className="text-zinc-500 hover:text-white cursor-pointer"
                        >
                          Cancel
                        </button>
                      </div>
                      {selectedFace.status === 'untagged' && selectedFace.suggested_person && (
                        <div className="flex items-center justify-between gap-2 rounded-lg border border-indigo-500/30 bg-indigo-500/10 px-2.5 py-1.5 text-xs">
                          <span className="flex items-center gap-1 truncate text-indigo-200">
                            <Sparkles className="h-3 w-3 shrink-0" />
                            <span className="truncate">
                              {selectedFace.suggested_person.person_name} (
                              {Math.round(selectedFace.suggested_person.score * 100)}%)
                            </span>
                          </span>
                          <Button
                            size="sm"
                            disabled={tagMutation.isPending}
                            onClick={() =>
                              tagMutation.mutate({
                                faceId: selectedFace.face_id,
                                action: 'tag',
                                name: selectedFace.suggested_person!.person_name,
                              })
                            }
                          >
                            Accept
                          </Button>
                        </div>
                      )}
                      <PersonCombobox
                        value={editName}
                        onChange={setEditName}
                        onSubmitName={(name) =>
                          tagMutation.mutate({
                            faceId: selectedFace.face_id,
                            action: 'tag',
                            name,
                          })
                        }
                      />
                      <div className="flex flex-wrap gap-1.5">
                        <Button
                          size="sm"
                          className="flex-1"
                          disabled={!editName.trim() || tagMutation.isPending}
                          onClick={() =>
                            tagMutation.mutate({
                              faceId: selectedFace.face_id,
                              action: 'tag',
                              name: editName.trim(),
                            })
                          }
                        >
                          Save
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={tagMutation.isPending}
                          onClick={() =>
                            tagMutation.mutate({
                              faceId: selectedFace.face_id,
                              action: 'ignore',
                            })
                          }
                        >
                          <SkipForward className="h-3.5 w-3.5" />
                          Ignore
                        </Button>
                        {(selectedFace.status === 'tagged' || selectedFace.source === 'manual') && (
                          <Button
                            size="sm"
                            variant="ghost"
                            className="w-full text-red-400 hover:bg-red-500/10 hover:text-red-300"
                            disabled={resetMutation.isPending}
                            onClick={() => resetMutation.mutate(selectedFace)}
                          >
                            {selectedFace.source === 'manual' ? (
                              <>
                                <Trash2 className="h-3.5 w-3.5" />
                                Delete Box
                              </>
                            ) : (
                              <>
                                <RotateCcw className="h-3.5 w-3.5" />
                                Remove Tag
                              </>
                            )}
                          </Button>
                        )}
                      </div>
                    </div>
                  )}

                  <div className="space-y-1.5">
                    {photo.faces.map((face, idx) => {
                      const label = face.person_name ?? `Face #${idx + 1}`
                      const canRemove = face.status === 'tagged' || face.source === 'manual'
                      return (
                        <div
                          key={face.face_id}
                          onClick={() => openEditor(face)}
                          className="flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-left text-sm transition-colors hover:border-zinc-600"
                        >
                          <div className="flex min-w-0 items-center gap-2">
                            <span className="truncate text-zinc-100">{label}</span>
                            <Badge
                              variant={
                                face.status === 'tagged'
                                  ? 'success'
                                  : face.status === 'ignored'
                                    ? 'secondary'
                                    : 'warning'
                              }
                            >
                              {face.status}
                            </Badge>
                          </div>
                          <div className="flex shrink-0 items-center gap-0.5">
                            <button
                              type="button"
                              aria-label={`Edit tag for ${label}`}
                              onClick={(e) => {
                                e.stopPropagation()
                                openEditor(face)
                              }}
                              className="rounded-md p-1.5 text-zinc-400 hover:bg-zinc-800 hover:text-white cursor-pointer"
                            >
                              <Pencil className="h-3.5 w-3.5" />
                            </button>
                            {canRemove && (
                              <button
                                type="button"
                                aria-label={`Remove tag for ${label}`}
                                disabled={resetMutation.isPending}
                                onClick={(e) => {
                                  e.stopPropagation()
                                  resetMutation.mutate(face)
                                }}
                                className="rounded-md p-1.5 text-zinc-400 hover:bg-red-500/15 hover:text-red-400 cursor-pointer"
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                              </button>
                            )}
                          </div>
                        </div>
                      )
                    })}
                    {photo.faces.length === 0 && (
                      <p className="text-xs text-zinc-500">
                        No faces detected. Click &ldquo;Add Face&rdquo; to draw one manually.
                      </p>
                    )}
                  </div>
                </aside>
              </div>
            )}
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>

      <AlertDialog.Root open={confirmDeleteOpen} onOpenChange={setConfirmDeleteOpen}>
        <AlertDialog.Portal>
          <AlertDialog.Overlay className="fixed inset-0 z-[60] bg-black/70" />
          <AlertDialog.Content className="fixed left-1/2 top-1/2 z-[60] w-full max-w-md -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-zinc-800 bg-zinc-950 p-6 shadow-2xl">
            <AlertDialog.Title className="text-base font-semibold text-white">
              Delete this photo?
            </AlertDialog.Title>
            <AlertDialog.Description className="mt-2 text-sm text-zinc-400">
              This permanently removes the image, its thumbnail, and all face tags from your library
              and search index.
            </AlertDialog.Description>
            <div className="mt-5 flex justify-end gap-2">
              <AlertDialog.Cancel asChild>
                <Button variant="ghost">Cancel</Button>
              </AlertDialog.Cancel>
              <AlertDialog.Action asChild>
                <Button
                  variant="destructive"
                  disabled={deleteMutation.isPending}
                  onClick={() => deleteMutation.mutate()}
                >
                  {deleteMutation.isPending ? 'Deleting…' : 'Delete Photo'}
                </Button>
              </AlertDialog.Action>
            </div>
          </AlertDialog.Content>
        </AlertDialog.Portal>
      </AlertDialog.Root>
    </>
  )
}
