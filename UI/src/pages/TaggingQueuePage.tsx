import { useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { CheckCircle2, Loader2 } from 'lucide-react'
import { photosApi } from '@/api/photos'
import { TaggingWizard } from '@/components/TaggingWizard'
import { Button } from '@/components/ui/button'

export function TaggingQueuePage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const explicitPhotoId = searchParams.get('photo')
  const [queueIdx, setQueueIdx] = useState(0)

  const queueQuery = useQuery({
    queryKey: ['photos', 'needs_tagging', 'queue'],
    queryFn: () => photosApi.list({ status: 'needs_tagging', page: 1, limit: 100 }),
    enabled: !explicitPhotoId,
  })

  const queueIds = explicitPhotoId
    ? [explicitPhotoId]
    : (queueQuery.data?.items ?? []).map((p) => p.id)
  const boundedIdx = Math.min(queueIdx, Math.max(0, queueIds.length - 1))
  const currentId = queueIds[boundedIdx] ?? null

  const photoQuery = useQuery({
    queryKey: ['photo', currentId],
    queryFn: () => photosApi.get(currentId!),
    enabled: Boolean(currentId),
  })

  if (!explicitPhotoId && queueQuery.isLoading) {
    return (
      <div className="flex items-center justify-center py-24 text-sm text-zinc-400">
        <Loader2 className="mr-2 h-5 w-5 animate-spin text-indigo-400" />
        Loading tagging queue…
      </div>
    )
  }

  if (!currentId) {
    return (
      <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-zinc-800 py-24 text-center">
        <CheckCircle2 className="mb-3 h-10 w-10 text-emerald-400" />
        <h1 className="text-lg font-semibold text-white">All caught up!</h1>
        <p className="mt-1 text-sm text-zinc-400">
          Every detected face in your library has been tagged or skipped.
        </p>
        <Button className="mt-5" onClick={() => navigate('/')}>
          Back to Gallery
        </Button>
      </div>
    )
  }

  if (photoQuery.isLoading || !photoQuery.data) {
    return (
      <div className="flex items-center justify-center py-24 text-sm text-zinc-400">
        <Loader2 className="mr-2 h-5 w-5 animate-spin text-indigo-400" />
        Loading photo…
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <TaggingWizard
        photo={photoQuery.data}
        queueIndex={boundedIdx}
        queueTotal={queueIds.length}
        onNextPhoto={() => setQueueIdx((i) => i + 1)}
        onDone={() => navigate('/')}
      />
    </div>
  )
}
