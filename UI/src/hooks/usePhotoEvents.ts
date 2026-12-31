import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import type { PhotoSummaryDTO } from '@/types/api'

export function usePhotoEvents(enabled: boolean) {
  const queryClient = useQueryClient()
  const navigate = useNavigate()

  useEffect(() => {
    if (!enabled || typeof EventSource === 'undefined') return

    const source = new EventSource('/api/photos/events', { withCredentials: true })

    source.addEventListener('photo.scanned', (ev) => {
      try {
        const photo = JSON.parse((ev as MessageEvent).data) as PhotoSummaryDTO
        queryClient.invalidateQueries({ queryKey: ['photos'] })
        queryClient.invalidateQueries({ queryKey: ['photo', photo.id] })
        if (photo.status === 'needs_tagging' && photo.untagged_count > 0) {
          toast.success(
            `Found ${photo.untagged_count} face${photo.untagged_count === 1 ? '' : 's'} in ${photo.original_filename}`,
            {
              action: {
                label: 'Tag Now',
                onClick: () => navigate(`/tag?photo=${encodeURIComponent(photo.id)}`),
              },
            },
          )
        } else if (photo.status === 'scan_failed') {
          toast.error(`Face scan failed for ${photo.original_filename}`)
        }
      } catch {
        // ignore malformed event
      }
    })

    source.addEventListener('photo.updated', (ev) => {
      try {
        const photo = JSON.parse((ev as MessageEvent).data) as PhotoSummaryDTO
        queryClient.invalidateQueries({ queryKey: ['photos'] })
        queryClient.invalidateQueries({ queryKey: ['photo', photo.id] })
        queryClient.invalidateQueries({ queryKey: ['search'] })
        queryClient.invalidateQueries({ queryKey: ['people'] })
      } catch {
        // ignore
      }
    })

    source.addEventListener('photo.deleted', () => {
      queryClient.invalidateQueries({ queryKey: ['photos'] })
      queryClient.invalidateQueries({ queryKey: ['search'] })
      queryClient.invalidateQueries({ queryKey: ['people'] })
    })

    return () => {
      source.close()
    }
  }, [enabled, queryClient, navigate])
}
