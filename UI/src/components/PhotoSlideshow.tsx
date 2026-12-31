import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ChevronLeft,
  ChevronRight,
  Maximize2,
  Minimize2,
  Pause,
  Play,
  X,
} from 'lucide-react'
import { photosApi } from '@/api/photos'
import type { Face, PhotoSummaryDTO } from '@/types/api'
import { cn } from '@/lib/utils'
import { Button } from './ui/button'

const INTERVAL_OPTIONS = [
  { label: '3s', value: 3000 },
  { label: '5s', value: 5000 },
  { label: '8s', value: 8000 },
  { label: '12s', value: 12000 },
]

export interface NameWaveTiming {
  staggerMs: number
  nameDurationMs: number
  slideDurationMs: number
}

/**
 * Computes staggered FIFO animation timing so multiple names overlap on screen
 * (at least 3 simultaneously when present) while fading out in exact fade-in order.
 */
export function computeNameWaveTiming(nameCount: number, intervalMs: number): NameWaveTiming {
  if (nameCount <= 1) {
    return {
      staggerMs: 0,
      nameDurationMs: intervalMs,
      slideDurationMs: intervalMs,
    }
  }
  const staggerMs = intervalMs <= 3000 ? 500 : 650
  const minNameDurationMs = Math.ceil(staggerMs * 4.2)
  const nameDurationMs = Math.max(minNameDurationMs, intervalMs - (nameCount - 1) * staggerMs)
  const slideDurationMs = Math.max(intervalMs, (nameCount - 1) * staggerMs + nameDurationMs)
  return { staggerMs, nameDurationMs, slideDurationMs }
}

interface PhotoSlideshowProps {
  open: boolean
  photos: PhotoSummaryDTO[]
  initialIndex?: number
  onClose: () => void
}

export function PhotoSlideshow({
  open,
  photos,
  initialIndex = 0,
  onClose,
}: PhotoSlideshowProps) {
  const queryClient = useQueryClient()
  const [index, setIndex] = useState(initialIndex)
  const [isPlaying, setIsPlaying] = useState(photos.length > 1)
  const [intervalMs, setIntervalMs] = useState(5000)
  const [isFullscreen, setIsFullscreen] = useState(false)
  const [timerTick, setTimerTick] = useState(0)
  const containerRef = useRef<HTMLDivElement>(null)

  const count = photos.length
  const safeIndex = count === 0 ? 0 : ((index % count) + count) % count
  const current = photos[safeIndex]
  const taggedNames = current?.tagged_names ?? []

  // Fetch full photo detail for face bounding boxes so names anchor directly on each person.
  const { data: currentDetail } = useQuery({
    queryKey: ['photo', current?.id],
    queryFn: () => photosApi.get(current!.id),
    enabled: open && Boolean(current?.id),
    staleTime: 60_000,
  })

  const taggedFaces: Face[] = useMemo(() => {
    if (!currentDetail?.faces) return []
    return currentDetail.faces
      .filter((f) => f.status === 'tagged' && Boolean(f.person_name))
      .slice()
      .sort((a, b) => a.bbox.x - b.bbox.x)
  }, [currentDetail])

  const waveCount = taggedFaces.length > 0 ? taggedFaces.length : taggedNames.length
  const { staggerMs, nameDurationMs, slideDurationMs } = computeNameWaveTiming(
    waveCount,
    intervalMs,
  )

  // Reset slide position & autoplay when opened.
  useEffect(() => {
    if (open) {
      const start = count === 0 ? 0 : Math.max(0, Math.min(initialIndex, count - 1))
      setIndex(start)
      setIsPlaying(count > 1)
      setTimerTick((t) => t + 1)
    }
  }, [open, initialIndex, count > 0])

  const goNext = useCallback(() => {
    if (count <= 1) return
    setIndex((prev) => (prev + 1) % count)
    setTimerTick((t) => t + 1)
  }, [count])

  const goPrev = useCallback(() => {
    if (count <= 1) return
    setIndex((prev) => (prev - 1 + count) % count)
    setTimerTick((t) => t + 1)
  }, [count])

  const togglePlay = useCallback(() => {
    if (count <= 1) return
    setIsPlaying((prev) => !prev)
    setTimerTick((t) => t + 1)
  }, [count])

  // Auto-advance after the full staggered name wave finishes.
  useEffect(() => {
    if (!open || !isPlaying || count <= 1) return
    const id = window.setTimeout(() => {
      setIndex((prev) => (prev + 1) % count)
    }, slideDurationMs)
    return () => window.clearTimeout(id)
  }, [open, isPlaying, count, safeIndex, slideDurationMs, timerTick])

  // Preload next image and prefetch its face bounding boxes for instant transitions.
  useEffect(() => {
    if (!open || count <= 1) return
    const nextPhoto = photos[(safeIndex + 1) % count]
    if (!nextPhoto) return
    const img = new Image()
    img.src = photosApi.originalUrl(nextPhoto.id)
    queryClient.prefetchQuery({
      queryKey: ['photo', nextPhoto.id],
      queryFn: () => photosApi.get(nextPhoto.id),
      staleTime: 60_000,
    })
  }, [open, count, safeIndex, photos, queryClient])

  // Keyboard shortcuts while slideshow is open.
  useEffect(() => {
    if (!open) return
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null
      if (target && (target.tagName === 'SELECT' || target.tagName === 'INPUT')) {
        return
      }
      if (e.key === 'ArrowRight') {
        e.preventDefault()
        goNext()
      } else if (e.key === 'ArrowLeft') {
        e.preventDefault()
        goPrev()
      } else if (e.key === ' ' || e.code === 'Space') {
        e.preventDefault()
        togglePlay()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [open, goNext, goPrev, togglePlay])

  // Track fullscreen changes cleanly.
  useEffect(() => {
    const onFullscreenChange = () => {
      setIsFullscreen(Boolean(document.fullscreenElement))
    }
    document.addEventListener('fullscreenchange', onFullscreenChange)
    return () => document.removeEventListener('fullscreenchange', onFullscreenChange)
  }, [])

  const canFullscreen =
    typeof document !== 'undefined' && typeof document.documentElement?.requestFullscreen === 'function'

  const toggleFullscreen = async () => {
    try {
      if (document.fullscreenElement) {
        await document.exitFullscreen()
      } else if (containerRef.current?.requestFullscreen) {
        await containerRef.current.requestFullscreen()
      }
    } catch {
      // ignore fullscreen denial
    }
  }

  const handleClose = () => {
    if (document.fullscreenElement) {
      document.exitFullscreen().catch(() => {})
    }
    onClose()
  }

  const progressPct = count > 0 ? ((safeIndex + 1) / count) * 100 : 0
  const hasAnyTag = taggedFaces.length > 0 || taggedNames.length > 0

  return (
    <Dialog.Root open={open && count > 0} onOpenChange={(isOpen) => !isOpen && handleClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black" />
        <Dialog.Content
          ref={containerRef}
          aria-describedby={undefined}
          className="fixed inset-0 z-50 flex flex-col bg-black text-white focus:outline-none"
        >
          {/* Top toolbar */}
          <div className="flex items-center justify-between gap-3 border-b border-white/10 bg-black/80 px-4 py-3 backdrop-blur-sm sm:px-6">
            <div className="flex min-w-0 items-center gap-3">
              <span className="shrink-0 rounded-full bg-white/10 px-2.5 py-0.5 text-xs font-medium text-zinc-200">
                {safeIndex + 1} / {count}
              </span>
              <Dialog.Title className="truncate text-sm font-medium text-white">
                {current?.original_filename ?? 'Slideshow'}
              </Dialog.Title>
            </div>

            <div className="flex shrink-0 items-center gap-2">
              <select
                aria-label="Slideshow interval"
                value={intervalMs}
                onChange={(e) => {
                  setIntervalMs(Number(e.target.value))
                  setTimerTick((t) => t + 1)
                }}
                className="h-8 rounded-lg border border-white/15 bg-zinc-900 px-2 text-xs text-zinc-100 focus:border-indigo-500 focus:outline-none cursor-pointer"
              >
                {INTERVAL_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>

              <Button
                size="sm"
                variant="secondary"
                disabled={count <= 1}
                onClick={togglePlay}
                aria-label={isPlaying ? 'Pause slideshow' : 'Play slideshow'}
              >
                {isPlaying ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4" />}
                <span className="hidden sm:inline">{isPlaying ? 'Pause' : 'Play'}</span>
              </Button>

              {canFullscreen && (
                <Button
                  size="icon"
                  variant="ghost"
                  onClick={toggleFullscreen}
                  aria-label={isFullscreen ? 'Exit fullscreen' : 'Enter fullscreen'}
                >
                  {isFullscreen ? (
                    <Minimize2 className="h-4 w-4" />
                  ) : (
                    <Maximize2 className="h-4 w-4" />
                  )}
                </Button>
              )}

              <Button
                size="icon"
                variant="ghost"
                onClick={handleClose}
                aria-label="Close slideshow"
              >
                <X className="h-4 w-4" />
              </Button>
            </div>
          </div>

          {/* Main image stage */}
          <div className="relative flex flex-1 items-center justify-center overflow-hidden p-4">
            {count > 1 && (
              <button
                type="button"
                aria-label="Previous photo"
                onClick={goPrev}
                className="absolute left-3 top-1/2 z-30 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full bg-black/55 text-white transition-colors hover:bg-black/85 cursor-pointer sm:left-5"
              >
                <ChevronLeft className="h-6 w-6" />
              </button>
            )}

            {current && (
              <div className="relative inline-block max-h-full max-w-full">
                <img
                  key={current.id}
                  src={photosApi.originalUrl(current.id)}
                  alt={current.original_filename}
                  className="animate-slideshow-photo block h-auto max-h-[calc(100vh-148px)] w-auto max-w-[calc(100vw-112px)] select-none rounded-lg object-contain shadow-2xl"
                />

                {/* Face-anchored glowing halos + fancy bold FIFO name callouts */}
                {taggedFaces.length > 0 && (
                  <div className="pointer-events-none absolute inset-0">
                    {taggedFaces.map((face, i) => {
                      const animClass = isPlaying
                        ? 'animate-slideshow-name-cinema'
                        : 'animate-slideshow-name-hold'
                      const animStyle = isPlaying
                        ? {
                            animationDuration: `${nameDurationMs}ms`,
                            animationDelay: `${i * staggerMs}ms`,
                          }
                        : {
                            animationDelay: `${i * 150}ms`,
                          }
                      const centerX = Math.max(
                        12,
                        Math.min(88, (face.bbox.x + face.bbox.w / 2) * 100),
                      )
                      const placeBelow = face.bbox.y + face.bbox.h < 0.82
                      const verticalStyle = placeBelow
                        ? { top: `${(face.bbox.y + face.bbox.h) * 100}%` }
                        : { bottom: `${(1 - face.bbox.y) * 100}%` }

                      return (
                        <div
                          key={`${current.id}-${face.face_id}-${safeIndex}-${isPlaying ? 'play' : 'pause'}`}
                          data-testid="slideshow-name-card"
                          style={{
                            left: `${centerX}%`,
                            ...verticalStyle,
                            ...animStyle,
                          }}
                          className={cn(
                            'absolute z-10 -translate-x-1/2 flex flex-col items-center',
                            placeBelow ? 'mt-2' : 'mb-2 flex-col-reverse',
                            animClass,
                          )}
                        >
                          <span
                            aria-hidden="true"
                            className="h-2 w-2 rounded-full bg-amber-300 shadow-[0_0_10px_rgba(252,211,77,0.95)]"
                          />
                          <div
                            data-testid="slideshow-name-flare"
                            data-paused={isPlaying ? 'false' : 'true'}
                            className="slideshow-name-flare"
                          >
                            <div className="slideshow-name-flare-inner relative overflow-hidden px-4 py-1.5">
                              <span
                                aria-hidden="true"
                                className="pointer-events-none absolute inset-x-3 top-0 h-px bg-gradient-to-r from-transparent via-amber-200/90 to-transparent"
                              />
                              <span className="whitespace-nowrap bg-gradient-to-r from-white via-amber-100 to-indigo-200 bg-clip-text text-base font-extrabold tracking-tight text-transparent drop-shadow-[0_2px_12px_rgba(0,0,0,0.9)] sm:text-xl">
                                {face.person_name}
                              </span>
                            </div>
                          </div>
                        </div>
                      )
                    })}
                  </div>
                )}
              </div>
            )}

            {/* Fallback centered wave while face bounding boxes are still loading */}
            {taggedFaces.length === 0 && taggedNames.length > 0 && (
              <>
                <div className="pointer-events-none absolute inset-x-0 bottom-0 h-44 bg-gradient-to-t from-black/80 via-black/30 to-transparent" />
                <div className="pointer-events-none absolute inset-x-4 bottom-6 z-10 flex flex-wrap items-center justify-center gap-3">
                  {taggedNames.map((name, i) => (
                    <div
                      key={`${current.id}-${safeIndex}-${i}-${isPlaying ? 'play' : 'pause'}`}
                      data-testid="slideshow-name-card"
                      style={
                        isPlaying
                          ? {
                              animationDuration: `${nameDurationMs}ms`,
                              animationDelay: `${i * staggerMs}ms`,
                            }
                          : {
                              animationDelay: `${i * 150}ms`,
                            }
                      }
                      className={cn(
                        isPlaying ? 'animate-slideshow-name-cinema' : 'animate-slideshow-name-hold',
                      )}
                    >
                      <div
                        data-testid="slideshow-name-flare"
                        data-paused={isPlaying ? 'false' : 'true'}
                        className="slideshow-name-flare slideshow-name-flare-lg"
                      >
                        <div className="slideshow-name-flare-inner relative overflow-hidden px-6 py-2.5 text-center">
                          <span
                            aria-hidden="true"
                            className="pointer-events-none absolute inset-x-4 top-0 h-px bg-gradient-to-r from-transparent via-amber-200/85 to-transparent"
                          />
                          <span className="bg-gradient-to-r from-white via-amber-100 to-indigo-200 bg-clip-text text-2xl font-extrabold tracking-tight text-transparent drop-shadow-[0_2px_16px_rgba(0,0,0,0.9)] sm:text-4xl">
                            {name}
                          </span>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              </>
            )}

            {count > 1 && (
              <button
                type="button"
                aria-label="Next photo"
                onClick={goNext}
                className="absolute right-3 top-1/2 z-30 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full bg-black/55 text-white transition-colors hover:bg-black/85 cursor-pointer sm:right-5"
              >
                <ChevronRight className="h-6 w-6" />
              </button>
            )}
          </div>

          {/* Bottom progress bar */}
          <div className="space-y-2.5 border-t border-white/10 bg-black/80 px-4 py-3 backdrop-blur-sm sm:px-6">
            {!hasAnyTag && (
              <div className="flex items-center justify-center">
                <span className="text-xs text-zinc-500">No tagged people</span>
              </div>
            )}

            {count <= 20 ? (
              <div className="flex items-center justify-center gap-1.5">
                {photos.map((p, i) => (
                  <button
                    key={p.id}
                    type="button"
                    aria-label={`Go to slide ${i + 1}`}
                    onClick={() => {
                      setIndex(i)
                      setTimerTick((t) => t + 1)
                    }}
                    className={cn(
                      'h-1.5 rounded-full transition-all cursor-pointer',
                      i === safeIndex ? 'w-6 bg-indigo-400' : 'w-1.5 bg-white/30 hover:bg-white/60',
                    )}
                  />
                ))}
              </div>
            ) : (
              <div className="mx-auto h-1 w-full max-w-md overflow-hidden rounded-full bg-white/15">
                <div
                  className="h-full bg-indigo-400 transition-all duration-300"
                  style={{ width: `${progressPct}%` }}
                />
              </div>
            )}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
