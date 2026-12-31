import React, { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Search, X } from 'lucide-react'
import { searchApi } from '@/api/search'
import { Badge } from './ui/badge'

const SEPARATOR_RE = /(?:\s+\band\b\s+|\s*[,&]\s*)/i

export function extractCurrentSegment(raw: string): string {
  const parts = raw.split(SEPARATOR_RE)
  return (parts[parts.length - 1] ?? '').trim()
}

export function replaceCurrentSegment(raw: string, selectedName: string): string {
  const match = raw.match(/^(.*(?:\s+\band\b\s+|\s*[,&]\s*))([^,&]*)$/i)
  if (match) {
    return `${match[1]}${selectedName}`
  }
  return selectedName
}

interface SearchBarProps {
  query: string
  onQueryChange: (nextQuery: string) => void
  onSubmit: (nextQuery: string) => void
  parsedNames?: string[]
}

export function SearchBar({ query, onQueryChange, onSubmit, parsedNames = [] }: SearchBarProps) {
  const [open, setOpen] = useState(false)
  const prefix = useMemo(() => extractCurrentSegment(query), [query])

  const { data } = useQuery({
    queryKey: ['search-autocomplete', prefix],
    queryFn: () => searchApi.autocompletePeople(prefix, 8),
    enabled: open && prefix.length > 0,
    staleTime: 10_000,
  })
  const suggestions = data?.items ?? []

  const handleSelectSuggestion = (name: string) => {
    const updated = replaceCurrentSegment(query, name)
    onQueryChange(updated)
    onSubmit(updated)
    setOpen(false)
  }

  const removeChip = (nameToRemove: string) => {
    const remaining = parsedNames.filter((n) => n !== nameToRemove)
    const next = remaining.join(' and ')
    onQueryChange(next)
    onSubmit(next)
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    onSubmit(query)
    setOpen(false)
  }

  return (
    <div className="w-full space-y-2">
      <form onSubmit={handleSubmit} className="relative">
        <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-zinc-400" />
        <input
          type="text"
          value={query}
          onFocus={() => setOpen(true)}
          onBlur={() => setTimeout(() => setOpen(false), 150)}
          onChange={(e) => {
            onQueryChange(e.target.value)
            setOpen(true)
          }}
          placeholder='Search by name… e.g. "john" or "mary and paul"'
          aria-label="Search photos by person names"
          className="h-11 w-full rounded-xl border border-zinc-700/80 bg-zinc-900/90 pl-10 pr-24 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/40"
        />
        <div className="absolute right-2 top-1/2 flex -translate-y-1/2 items-center gap-1">
          {query && (
            <button
              type="button"
              onClick={() => {
                onQueryChange('')
                onSubmit('')
              }}
              aria-label="Clear search"
              className="rounded-md p-1.5 text-zinc-400 hover:bg-zinc-800 hover:text-white cursor-pointer"
            >
              <X className="h-4 w-4" />
            </button>
          )}
          <button
            type="submit"
            className="rounded-lg bg-indigo-500 px-3 py-1.5 text-xs font-medium text-white hover:bg-indigo-400 cursor-pointer"
          >
            Search
          </button>
        </div>

        {open && suggestions.length > 0 && (
          <div className="absolute z-40 mt-1.5 w-full overflow-hidden rounded-xl border border-zinc-700 bg-zinc-900 shadow-2xl">
            {suggestions.map((person) => (
              <button
                key={person.id}
                type="button"
                onMouseDown={(e) => {
                  e.preventDefault()
                  handleSelectSuggestion(person.display_name)
                }}
                className="flex w-full items-center justify-between px-4 py-2.5 text-left text-sm text-zinc-200 hover:bg-zinc-800 cursor-pointer"
              >
                <span>{person.display_name}</span>
                <span className="text-xs text-zinc-400">
                  {person.photo_count} photo{person.photo_count === 1 ? '' : 's'}
                </span>
              </button>
            ))}
          </div>
        )}
      </form>

      {parsedNames.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 text-xs text-zinc-400">
          <span>Matching photos containing ALL of:</span>
          {parsedNames.map((name) => (
            <Badge key={name} variant="default" className="gap-1.5 capitalize">
              {name}
              <button
                type="button"
                onClick={() => removeChip(name)}
                aria-label={`Remove ${name} filter`}
                className="rounded-full hover:text-white cursor-pointer"
              >
                <X className="h-3 w-3" />
              </button>
            </Badge>
          ))}
        </div>
      )}
    </div>
  )
}
