import { AlertTriangle, Check, Loader2, Tag, Trash2 } from 'lucide-react'
import { photosApi } from '@/api/photos'
import type { PhotoSummaryDTO } from '@/types/api'
import { cn } from '@/lib/utils'
import { Badge } from './ui/badge'

interface PhotoGridProps {
  photos: PhotoSummaryDTO[]
  onOpenPhoto: (id: string) => void
  onTagPhoto: (id: string) => void
  onDeletePhoto?: (photo: PhotoSummaryDTO) => void
  selectable?: boolean
  selectedIds?: Set<string>
  onToggleSelect?: (id: string) => void
}

export function PhotoGrid({
  photos,
  onOpenPhoto,
  onTagPhoto,
  onDeletePhoto,
  selectable = false,
  selectedIds,
  onToggleSelect,
}: PhotoGridProps) {
  return (
    <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
      {photos.map((photo) => {
        const isSelected = Boolean(selectedIds?.has(photo.id))

        return (
          <div
            key={photo.id}
            onClick={() => {
              if (selectable && onToggleSelect) {
                onToggleSelect(photo.id)
              } else {
                onOpenPhoto(photo.id)
              }
            }}
            className={cn(
              'group relative aspect-square cursor-pointer overflow-hidden rounded-xl border bg-zinc-900 transition-all',
              isSelected
                ? 'border-indigo-500 ring-2 ring-indigo-500/80'
                : 'border-zinc-800/80 hover:border-indigo-500/60 hover:shadow-lg hover:shadow-indigo-950/30',
            )}
          >
            <img
              src={photosApi.thumbnailUrl(photo.id)}
              alt={photo.original_filename}
              loading="lazy"
              className={cn(
                'h-full w-full object-cover transition-transform duration-300',
                isSelected ? 'scale-[0.98] opacity-90' : 'group-hover:scale-105',
              )}
            />

            {onToggleSelect && (selectable || isSelected) && (
              <button
                type="button"
                aria-label={`Select ${photo.original_filename}`}
                aria-pressed={isSelected}
                onClick={(e) => {
                  e.stopPropagation()
                  onToggleSelect(photo.id)
                }}
                className={cn(
                  'absolute left-2 top-2 z-10 flex h-6 w-6 items-center justify-center rounded-full border transition-all cursor-pointer',
                  isSelected
                    ? 'border-indigo-400 bg-indigo-500 text-white shadow'
                    : 'border-white/70 bg-black/50 text-transparent hover:border-white hover:bg-black/70',
                )}
              >
                <Check className="h-3.5 w-3.5" />
              </button>
            )}

            {onDeletePhoto && !selectable && (
              <button
                type="button"
                aria-label={`Delete ${photo.original_filename}`}
                onClick={(e) => {
                  e.stopPropagation()
                  onDeletePhoto(photo)
                }}
                className="absolute right-2 top-2 z-10 flex h-7 w-7 items-center justify-center rounded-full bg-black/65 text-zinc-200 opacity-0 backdrop-blur-sm transition-all hover:bg-red-600 hover:text-white group-hover:opacity-100 focus-visible:opacity-100 cursor-pointer"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            )}

            <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/85 via-black/40 to-transparent p-2.5 pt-8">
              {photo.status === 'scanning' && (
                <Badge variant="default" className="backdrop-blur-sm">
                  <Loader2 className="h-3 w-3 animate-spin" />
                  Scanning…
                </Badge>
              )}
              {photo.status === 'scan_failed' && (
                <Badge variant="danger" className="backdrop-blur-sm">
                  <AlertTriangle className="h-3 w-3" />
                  Scan failed
                </Badge>
              )}
              {photo.status === 'needs_tagging' && photo.untagged_count > 0 && (
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation()
                    onTagPhoto(photo.id)
                  }}
                  className="inline-flex items-center gap-1 rounded-full bg-amber-400 px-2.5 py-1 text-[11px] font-semibold text-zinc-950 shadow hover:bg-amber-300 cursor-pointer"
                >
                  <Tag className="h-3 w-3" />
                  Tag {photo.untagged_count} face{photo.untagged_count === 1 ? '' : 's'}
                </button>
              )}
              {photo.status === 'ready' && photo.tagged_names && photo.tagged_names.length > 0 && (
                <div className="flex flex-wrap gap-1">
                  {photo.tagged_names.slice(0, 3).map((name) => (
                    <span
                      key={name}
                      className="rounded bg-zinc-950/75 px-1.5 py-0.5 text-[11px] font-medium text-zinc-100 backdrop-blur-sm"
                    >
                      {name}
                    </span>
                  ))}
                  {photo.tagged_names.length > 3 && (
                    <span className="rounded bg-zinc-950/75 px-1.5 py-0.5 text-[11px] text-zinc-300">
                      +{photo.tagged_names.length - 3}
                    </span>
                  )}
                </div>
              )}
            </div>
          </div>
        )
      })}
    </div>
  )
}
