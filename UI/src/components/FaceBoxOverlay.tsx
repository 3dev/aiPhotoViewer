import React, { useRef, useState } from 'react'
import { cn } from '@/lib/utils'
import type { BBox, Face } from '@/types/api'

interface FaceBoxOverlayProps {
  faces: Face[]
  activeFaceId?: string | null
  showLabels?: boolean
  drawMode?: boolean
  onSelectFace?: (faceId: string) => void
  onDrawComplete?: (bbox: BBox) => void
  className?: string
}

export function FaceBoxOverlay({
  faces,
  activeFaceId,
  showLabels = true,
  drawMode = false,
  onSelectFace,
  onDrawComplete,
  className,
}: FaceBoxOverlayProps) {
  const containerRef = useRef<HTMLDivElement>(null)
  const [dragStart, setDragStart] = useState<{ x: number; y: number } | null>(null)
  const [draftBox, setDraftBox] = useState<BBox | null>(null)

  const getNormalizedPoint = (e: React.MouseEvent<HTMLDivElement>) => {
    const rect = containerRef.current?.getBoundingClientRect()
    if (!rect || rect.width === 0 || rect.height === 0) return null
    return {
      x: Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width)),
      y: Math.max(0, Math.min(1, (e.clientY - rect.top) / rect.height)),
    }
  }

  const handleMouseDown = (e: React.MouseEvent<HTMLDivElement>) => {
    if (!drawMode) return
    e.preventDefault()
    const pt = getNormalizedPoint(e)
    if (!pt) return
    setDragStart(pt)
    setDraftBox({ x: pt.x, y: pt.y, w: 0, h: 0 })
  }

  const handleMouseMove = (e: React.MouseEvent<HTMLDivElement>) => {
    if (!drawMode || !dragStart) return
    const pt = getNormalizedPoint(e)
    if (!pt) return
    setDraftBox({
      x: Math.min(dragStart.x, pt.x),
      y: Math.min(dragStart.y, pt.y),
      w: Math.abs(pt.x - dragStart.x),
      h: Math.abs(pt.y - dragStart.y),
    })
  }

  const handleMouseUp = () => {
    if (!drawMode || !draftBox) return
    setDragStart(null)
    if (draftBox.w >= 0.02 && draftBox.h >= 0.02) {
      onDrawComplete?.({
        x: Number(draftBox.x.toFixed(5)),
        y: Number(draftBox.y.toFixed(5)),
        w: Number(draftBox.w.toFixed(5)),
        h: Number(draftBox.h.toFixed(5)),
      })
    }
    setDraftBox(null)
  }

  return (
    <div
      ref={containerRef}
      onMouseDown={handleMouseDown}
      onMouseMove={handleMouseMove}
      onMouseUp={handleMouseUp}
      onMouseLeave={handleMouseUp}
      className={cn(
        'absolute inset-0 select-none',
        drawMode ? 'cursor-crosshair z-20' : 'pointer-events-none',
        className,
      )}
    >
      {faces.map((face) => {
        const isActive = face.face_id === activeFaceId
        const isIgnored = face.status === 'ignored'
        const isTagged = face.status === 'tagged'
        const colorClass = isActive
          ? 'border-amber-400 shadow-[0_0_0_9999px_rgba(0,0,0,0.45)] z-10'
          : isTagged
            ? 'border-emerald-400/90 hover:border-emerald-300'
            : isIgnored
              ? 'border-zinc-500/60 border-dashed opacity-60'
              : 'border-indigo-400/90 hover:border-indigo-300'

        return (
          <button
            key={face.face_id}
            type="button"
            onClick={(e) => {
              if (drawMode) return
              e.stopPropagation()
              onSelectFace?.(face.face_id)
            }}
            style={{
              left: `${face.bbox.x * 100}%`,
              top: `${face.bbox.y * 100}%`,
              width: `${face.bbox.w * 100}%`,
              height: `${face.bbox.h * 100}%`,
            }}
            aria-label={face.person_name ? `Face: ${face.person_name}` : `Face (${face.status})`}
            className={cn(
              'absolute rounded-md border-2 transition-all pointer-events-auto focus:outline-none',
              drawMode && 'pointer-events-none',
              colorClass,
            )}
          >
            {showLabels && (isActive || isTagged || isIgnored || face.suggested_person) && (
              <span
                className={cn(
                  'absolute -bottom-6 left-1/2 -translate-x-1/2 whitespace-nowrap rounded px-1.5 py-0.5 text-[11px] font-medium shadow',
                  isActive
                    ? 'bg-amber-400 text-zinc-950'
                    : isTagged
                      ? 'bg-emerald-500 text-zinc-950'
                      : isIgnored
                        ? 'bg-zinc-700 text-zinc-200'
                        : 'bg-indigo-500/90 text-white',
                )}
              >
                {isTagged
                  ? face.person_name
                  : isIgnored
                    ? 'Ignored'
                    : face.suggested_person
                      ? `${face.suggested_person.person_name}?`
                      : 'Name this face'}
              </span>
            )}
          </button>
        )
      })}

      {draftBox && (
        <div
          style={{
            left: `${draftBox.x * 100}%`,
            top: `${draftBox.y * 100}%`,
            width: `${draftBox.w * 100}%`,
            height: `${draftBox.h * 100}%`,
          }}
          className="absolute rounded-md border-2 border-dashed border-sky-400 bg-sky-400/15"
        />
      )}
    </div>
  )
}
