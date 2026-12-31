import * as React from 'react'
import { cn } from '@/lib/utils'

export function Badge({
  className,
  variant = 'default',
  ...props
}: React.HTMLAttributes<HTMLSpanElement> & {
  variant?: 'default' | 'secondary' | 'warning' | 'success' | 'danger'
}) {
  const variants: Record<string, string> = {
    default: 'bg-indigo-500/20 text-indigo-300 border-indigo-500/30',
    secondary: 'bg-zinc-800 text-zinc-300 border-zinc-700',
    warning: 'bg-amber-500/20 text-amber-300 border-amber-500/30',
    success: 'bg-emerald-500/20 text-emerald-300 border-emerald-500/30',
    danger: 'bg-red-500/20 text-red-300 border-red-500/30',
  }
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs font-medium',
        variants[variant],
        className,
      )}
      {...props}
    />
  )
}
