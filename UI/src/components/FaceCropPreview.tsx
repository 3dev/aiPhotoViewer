import { useEffect, useRef } from 'react'
import type { BBox } from '@/types/api'

interface FaceCropPreviewProps {
  imageUrl: string
  bbox: BBox
  size?: number
}

export function FaceCropPreview({ imageUrl, bbox, size = 144 }: FaceCropPreviewProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null)

  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext('2d')
    if (!ctx) return

    const img = new Image()
    img.crossOrigin = 'use-credentials'
    img.onload = () => {
      // Add ~25% context padding around the face bounding box.
      const padX = bbox.w * 0.25
      const padY = bbox.h * 0.25
      const sx = Math.max(0, bbox.x - padX) * img.naturalWidth
      const sy = Math.max(0, bbox.y - padY) * img.naturalHeight
      const sw = Math.min(1, bbox.x + bbox.w + padX) * img.naturalWidth - sx
      const sh = Math.min(1, bbox.y + bbox.h + padY) * img.naturalHeight - sy

      ctx.clearRect(0, 0, size, size)
      ctx.fillStyle = '#18181b'
      ctx.fillRect(0, 0, size, size)

      // Center-crop square region keeping aspect ratio.
      const side = Math.max(sw, sh)
      const cx = sx + sw / 2
      const cy = sy + sh / 2
      const cropX = Math.max(0, Math.min(img.naturalWidth - side, cx - side / 2))
      const cropY = Math.max(0, Math.min(img.naturalHeight - side, cy - side / 2))
      const effSide = Math.min(side, img.naturalWidth, img.naturalHeight)

      ctx.drawImage(img, cropX, cropY, effSide, effSide, 0, 0, size, size)
    }
    img.src = imageUrl
  }, [imageUrl, bbox, size])

  return (
    <canvas
      ref={canvasRef}
      width={size}
      height={size}
      className="rounded-xl border border-zinc-700 bg-zinc-900 shadow-inner"
      aria-label="Zoomed face preview"
    />
  )
}
