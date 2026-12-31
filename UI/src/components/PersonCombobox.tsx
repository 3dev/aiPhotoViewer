import React, { useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Plus, UserCheck } from 'lucide-react'
import { searchApi } from '@/api/search'
import { Input } from './ui/input'
import { cn } from '@/lib/utils'

interface PersonComboboxProps {
  value: string
  onChange: (value: string) => void
  onSubmitName: (name: string) => void
  autoFocus?: boolean
  placeholder?: string
  disabled?: boolean
}

export function PersonCombobox({
  value,
  onChange,
  onSubmitName,
  autoFocus = true,
  placeholder = 'Type a name and press Enter…',
  disabled = false,
}: PersonComboboxProps) {
  const [open, setOpen] = useState(false)
  const [activeIdx, setActiveIdx] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)
  const blurTimerRef = useRef<number | null>(null)

  useEffect(() => {
    return () => {
      if (blurTimerRef.current !== null) {
        window.clearTimeout(blurTimerRef.current)
      }
    }
  }, [])

  useEffect(() => {
    if (autoFocus && !disabled) {
      inputRef.current?.focus()
    }
  }, [autoFocus, disabled])

  const trimmed = value.trim()
  const { data } = useQuery({
    queryKey: ['autocomplete', trimmed],
    queryFn: () => searchApi.autocompletePeople(trimmed, 8),
    enabled: open || trimmed.length > 0,
    staleTime: 10_000,
  })

  const suggestions = data?.items ?? []
  const exactExists = suggestions.some(
    (s) => s.normalized_name === trimmed.toLowerCase(),
  )
  const showCreate = trimmed.length > 0 && !exactExists

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    const total = suggestions.length + (showCreate ? 1 : 0)
    if (e.key === 'ArrowDown' && total > 0) {
      e.preventDefault()
      setOpen(true)
      setActiveIdx((prev) => (prev + 1) % total)
    } else if (e.key === 'ArrowUp' && total > 0) {
      e.preventDefault()
      setActiveIdx((prev) => (prev - 1 + total) % total)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      if (open && suggestions[activeIdx]) {
        onSubmitName(suggestions[activeIdx].display_name)
        setOpen(false)
      } else if (trimmed) {
        onSubmitName(trimmed)
        setOpen(false)
      }
    } else if (e.key === 'Escape') {
      setOpen(false)
    }
  }

  return (
    <div className="relative w-full">
      <Input
        ref={inputRef}
        value={value}
        disabled={disabled}
        placeholder={placeholder}
        onFocus={() => {
          if (blurTimerRef.current !== null) {
            window.clearTimeout(blurTimerRef.current)
            blurTimerRef.current = null
          }
          setOpen(true)
        }}
        onBlur={() => {
          blurTimerRef.current = window.setTimeout(() => {
            blurTimerRef.current = null
            setOpen(false)
          }, 150)
        }}
        onChange={(e) => {
          onChange(e.target.value)
          setActiveIdx(0)
          setOpen(true)
        }}
        onKeyDown={handleKeyDown}
        aria-label="Person name"
        autoComplete="off"
      />
      {open && (suggestions.length > 0 || showCreate) && (
        <div className="absolute z-40 mt-1.5 w-full overflow-hidden rounded-lg border border-zinc-700 bg-zinc-900 shadow-xl">
          {suggestions.map((person, idx) => (
            <button
              key={person.id}
              type="button"
              onMouseDown={(e) => {
                e.preventDefault()
                onSubmitName(person.display_name)
                setOpen(false)
              }}
              className={cn(
                'flex w-full items-center justify-between px-3 py-2 text-left text-sm transition-colors cursor-pointer',
                idx === activeIdx ? 'bg-indigo-600/30 text-white' : 'text-zinc-200 hover:bg-zinc-800',
              )}
            >
              <span className="flex items-center gap-2">
                <UserCheck className="h-3.5 w-3.5 text-emerald-400" />
                {person.display_name}
              </span>
              <span className="text-xs text-zinc-400">
                {person.photo_count} photo{person.photo_count === 1 ? '' : 's'}
              </span>
            </button>
          ))}
          {showCreate && (
            <button
              type="button"
              onMouseDown={(e) => {
                e.preventDefault()
                onSubmitName(trimmed)
                setOpen(false)
              }}
              className={cn(
                'flex w-full items-center gap-2 border-t border-zinc-800 px-3 py-2 text-left text-sm transition-colors cursor-pointer',
                activeIdx === suggestions.length
                  ? 'bg-indigo-600/30 text-white'
                  : 'text-indigo-300 hover:bg-zinc-800',
              )}
            >
              <Plus className="h-3.5 w-3.5" />
              Tag as new person &ldquo;{trimmed}&rdquo;
            </button>
          )}
        </div>
      )}
    </div>
  )
}
