import { useEffect, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import * as AlertDialog from '@radix-ui/react-alert-dialog'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckSquare, Images, Loader2, Play, SearchX, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { photosApi } from '@/api/photos'
import { searchApi } from '@/api/search'
import type { PhotoStatus, PhotoSummaryDTO } from '@/types/api'
import { SearchBar } from '@/components/SearchBar'
import { PhotoGrid } from '@/components/PhotoGrid'
import { PhotoLightbox } from '@/components/PhotoLightbox'
import { PhotoSlideshow } from '@/components/PhotoSlideshow'
import { Pagination } from '@/components/Pagination'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

const STATUS_TABS: { value: PhotoStatus | 'all'; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'needs_tagging', label: 'Needs Tagging' },
  { value: 'scanning', label: 'Scanning' },
  { value: 'ready', label: 'Ready' },
]

const MIN_PAGE_SIZE = 1
const MAX_PAGE_SIZE = 15

export function GalleryPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const activeQuery = (searchParams.get('q') ?? '').trim()
  const rawPage = Number(searchParams.get('page') ?? '1')
  const page = Number.isInteger(rawPage) && rawPage >= 1 ? rawPage : 1

  const [draftQuery, setDraftQuery] = useState(activeQuery)
  const [status, setStatus] = useState<PhotoStatus | 'all'>('all')
  const [pageSize, setPageSize] = useState<number>(MAX_PAGE_SIZE)
  const [lightboxId, setLightboxId] = useState<string | null>(null)
  const [slideshowOpen, setSlideshowOpen] = useState(false)
  const [selectMode, setSelectMode] = useState(false)
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [pendingDelete, setPendingDelete] = useState<PhotoSummaryDTO[]>([])

  useEffect(() => {
    setDraftQuery(activeQuery)
    setSelectMode(false)
    setSelectedIds(new Set())
  }, [activeQuery])

  const isSearching = activeQuery.length > 0

  const galleryQuery = useQuery({
    queryKey: ['photos', status, page, pageSize],
    queryFn: () => photosApi.list({ status, page, limit: pageSize }),
    enabled: !isSearching,
  })

  const searchQuery = useQuery({
    queryKey: ['search', activeQuery, page, pageSize],
    queryFn: () => searchApi.search(activeQuery, page, pageSize),
    enabled: isSearching,
  })

  const deleteMutation = useMutation({
    mutationFn: async (items: PhotoSummaryDTO[]) => {
      const results = await Promise.allSettled(items.map((item) => photosApi.delete(item.id)))
      const succeeded = results.filter((r) => r.status === 'fulfilled').length
      const failed = results.length - succeeded
      return { succeeded, failed }
    },
    onSuccess: ({ succeeded, failed }) => {
      queryClient.invalidateQueries({ queryKey: ['photos'] })
      queryClient.invalidateQueries({ queryKey: ['search'] })
      queryClient.invalidateQueries({ queryKey: ['people'] })
      if (succeeded > 0) {
        toast.success(`Deleted ${succeeded} photo${succeeded === 1 ? '' : 's'}`)
      }
      if (failed > 0) {
        toast.error(`Failed to delete ${failed} photo${failed === 1 ? '' : 's'}`)
      }
      setPendingDelete([])
      setSelectedIds(new Set())
      setSelectMode(false)
    },
  })

  const updateParams = (q: string, nextPage: number) => {
    const next: Record<string, string> = {}
    if (q) next.q = q
    if (nextPage > 1) next.page = String(nextPage)
    setSearchParams(next)
  }

  const handleSubmitSearch = (next: string) => {
    updateParams(next.trim(), 1)
  }

  const handlePageChange = (nextPage: number) => {
    setSelectedIds(new Set())
    setSelectMode(false)
    updateParams(activeQuery, Math.max(1, nextPage))
    window.scrollTo?.({ top: 0, behavior: 'smooth' })
  }

  const handlePageSizeChange = (nextSize: number) => {
    const clamped = Math.max(MIN_PAGE_SIZE, Math.min(MAX_PAGE_SIZE, Math.round(nextSize)))
    setPageSize(clamped)
    setSelectedIds(new Set())
    setSelectMode(false)
    updateParams(activeQuery, 1)
  }

  const photos = isSearching ? searchQuery.data?.items ?? [] : galleryQuery.data?.items ?? []
  const loading = isSearching ? searchQuery.isLoading : galleryQuery.isLoading
  const parsedNames = isSearching ? searchQuery.data?.parsed_names ?? [] : []
  const totalCount = isSearching ? searchQuery.data?.total ?? 0 : galleryQuery.data?.total ?? 0

  // Lazily fetch up to 100 matching photos so slideshow plays across pages.
  const slideshowQuery = useQuery({
    queryKey: ['slideshow', isSearching ? 'search' : 'photos', isSearching ? activeQuery : status],
    queryFn: () =>
      isSearching
        ? searchApi.search(activeQuery, 1, 100).then((r) => r.items)
        : photosApi.list({ status, page: 1, limit: 100 }).then((r) => r.items),
    enabled: slideshowOpen && totalCount > photos.length,
  })
  const slideshowPhotos =
    slideshowQuery.data && slideshowQuery.data.length > 0 ? slideshowQuery.data : photos

  // Recover automatically if the last item(s) on a page were deleted.
  useEffect(() => {
    if (!loading && totalCount > 0 && photos.length === 0 && page > 1) {
      const lastPage = Math.max(1, Math.ceil(totalCount / pageSize))
      updateParams(activeQuery, lastPage)
    }
  }, [loading, totalCount, photos.length, page, pageSize, activeQuery])

  const toggleSelect = (id: string) => {
    setSelectedIds((prev) => {
      const next = new Set(prev)
      if (next.has(id)) {
        next.delete(id)
      } else {
        next.add(id)
      }
      return next
    })
  }

  const allSelected = photos.length > 0 && photos.every((p) => selectedIds.has(p.id))

  const toggleSelectAll = () => {
    if (allSelected) {
      setSelectedIds(new Set())
    } else {
      setSelectedIds(new Set(photos.map((p) => p.id)))
    }
  }

  const exitSelectMode = () => {
    setSelectMode(false)
    setSelectedIds(new Set())
  }

  const deleteCount = pendingDelete.length

  return (
    <div className="space-y-6">
      <div className="space-y-4">
        <SearchBar
          query={draftQuery}
          onQueryChange={setDraftQuery}
          onSubmit={handleSubmitSearch}
          parsedNames={parsedNames}
        />

        <div className="flex flex-wrap items-center justify-between gap-3">
          {!isSearching ? (
            <div className="flex items-center gap-1 rounded-xl border border-zinc-800 bg-zinc-900/70 p-1">
              {STATUS_TABS.map((tab) => (
                <button
                  key={tab.value}
                  type="button"
                  onClick={() => {
                    setStatus(tab.value)
                    exitSelectMode()
                    updateParams(activeQuery, 1)
                  }}
                  className={cn(
                    'rounded-lg px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer',
                    status === tab.value
                      ? 'bg-indigo-500 text-white'
                      : 'text-zinc-400 hover:text-zinc-100',
                  )}
                >
                  {tab.label}
                  {tab.value === 'needs_tagging' &&
                    (galleryQuery.data?.needs_tagging_count ?? 0) > 0 && (
                      <span className="ml-1.5 rounded-full bg-amber-400 px-1.5 py-0.5 text-[10px] font-bold text-zinc-950">
                        {galleryQuery.data?.needs_tagging_count}
                      </span>
                    )}
                </button>
              ))}
            </div>
          ) : (
            <div />
          )}

          <div className="flex items-center gap-2">
            {selectMode ? (
              <>
                <span className="text-xs font-medium text-zinc-300">
                  {selectedIds.size} selected
                </span>
                <Button size="sm" variant="outline" onClick={toggleSelectAll}>
                  {allSelected ? 'Deselect all' : 'Select all'}
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  disabled={selectedIds.size === 0 || deleteMutation.isPending}
                  onClick={() => setPendingDelete(photos.filter((p) => selectedIds.has(p.id)))}
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  Delete ({selectedIds.size})
                </Button>
                <Button size="sm" variant="ghost" onClick={exitSelectMode}>
                  Cancel
                </Button>
              </>
            ) : (
              <>
                <p className="text-xs text-zinc-500">
                  {totalCount} photo{totalCount === 1 ? '' : 's'}
                </p>
                {photos.length > 0 && (
                  <>
                    <Button size="sm" variant="secondary" onClick={() => setSlideshowOpen(true)}>
                      <Play className="h-3.5 w-3.5" />
                      Slideshow
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => setSelectMode(true)}>
                      <CheckSquare className="h-3.5 w-3.5" />
                      Select
                    </Button>
                  </>
                )}
              </>
            )}
          </div>
        </div>
      </div>

      {loading ? (
        <div className="flex items-center justify-center py-24 text-sm text-zinc-400">
          <Loader2 className="mr-2 h-5 w-5 animate-spin text-indigo-400" />
          Loading photos…
        </div>
      ) : photos.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-zinc-800 py-24 text-center">
          {isSearching ? (
            <>
              <SearchX className="mb-3 h-10 w-10 text-zinc-600" />
              <h2 className="text-base font-semibold text-white">No matching photos found</h2>
              <p className="mt-1 max-w-sm text-xs text-zinc-400">
                No photos contain all of: <strong>{parsedNames.join(', ')}</strong>.
              </p>
            </>
          ) : (
            <>
              <Images className="mb-3 h-10 w-10 text-zinc-600" />
              <h2 className="text-base font-semibold text-white">Your gallery is empty</h2>
              <p className="mt-1 text-xs text-zinc-400">
                Click the <strong>Upload</strong> button in the header to add photos and detect
                faces automatically.
              </p>
            </>
          )}
        </div>
      ) : (
        <>
          <PhotoGrid
            photos={photos}
            onOpenPhoto={(id) => setLightboxId(id)}
            onTagPhoto={(id) => navigate(`/tag?photo=${encodeURIComponent(id)}`)}
            onDeletePhoto={(photo) => setPendingDelete([photo])}
            selectable={selectMode}
            selectedIds={selectedIds}
            onToggleSelect={toggleSelect}
          />
          {totalCount > 0 && (
            <Pagination
              page={page}
              pageSize={pageSize}
              total={totalCount}
              onPageChange={handlePageChange}
              onPageSizeChange={handlePageSizeChange}
            />
          )}
        </>
      )}

      <PhotoLightbox
        photoId={lightboxId}
        onClose={() => setLightboxId(null)}
        onOpenTagWizard={(id) => navigate(`/tag?photo=${encodeURIComponent(id)}`)}
      />

      <PhotoSlideshow
        open={slideshowOpen}
        photos={slideshowPhotos}
        onClose={() => setSlideshowOpen(false)}
      />

      <AlertDialog.Root
        open={deleteCount > 0}
        onOpenChange={(open) => {
          if (!open && !deleteMutation.isPending) setPendingDelete([])
        }}
      >
        <AlertDialog.Portal>
          <AlertDialog.Overlay className="fixed inset-0 z-[60] bg-black/70" />
          <AlertDialog.Content className="fixed left-1/2 top-1/2 z-[60] w-full max-w-md -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-zinc-800 bg-zinc-950 p-6 shadow-2xl">
            <AlertDialog.Title className="text-base font-semibold text-white">
              {deleteCount === 1
                ? `Delete "${pendingDelete[0].original_filename}"?`
                : `Delete ${deleteCount} photos?`}
            </AlertDialog.Title>
            <AlertDialog.Description className="mt-2 text-sm text-zinc-400">
              {deleteCount === 1
                ? 'This permanently removes the image, its thumbnail, and all face tags from your library and search index.'
                : `This permanently removes ${deleteCount} images, their thumbnails, and all associated face tags from your library and search index.`}
            </AlertDialog.Description>
            <div className="mt-5 flex justify-end gap-2">
              <AlertDialog.Cancel asChild>
                <Button variant="ghost" disabled={deleteMutation.isPending}>
                  Cancel
                </Button>
              </AlertDialog.Cancel>
              <AlertDialog.Action asChild>
                <Button
                  variant="destructive"
                  disabled={deleteMutation.isPending}
                  onClick={(e) => {
                    e.preventDefault()
                    deleteMutation.mutate(pendingDelete)
                  }}
                >
                  {deleteMutation.isPending
                    ? 'Deleting…'
                    : deleteCount === 1
                      ? 'Delete Photo'
                      : `Delete ${deleteCount} Photos`}
                </Button>
              </AlertDialog.Action>
            </div>
          </AlertDialog.Content>
        </AlertDialog.Portal>
      </AlertDialog.Root>
    </div>
  )
}
