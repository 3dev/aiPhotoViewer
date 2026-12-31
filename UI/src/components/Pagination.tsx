import { ChevronLeft, ChevronRight } from 'lucide-react'
import { Button } from './ui/button'
import { cn } from '@/lib/utils'

const PAGE_SIZE_OPTIONS = Array.from({ length: 15 }, (_, i) => i + 1)

interface PaginationProps {
  page: number
  pageSize: number
  total: number
  onPageChange: (nextPage: number) => void
  onPageSizeChange: (nextSize: number) => void
}

function buildPageNumbers(current: number, totalPages: number): (number | 'ellipsis')[] {
  if (totalPages <= 7) {
    return Array.from({ length: totalPages }, (_, i) => i + 1)
  }

  const pages: (number | 'ellipsis')[] = [1]
  const start = Math.max(2, current - 1)
  const end = Math.min(totalPages - 1, current + 1)

  if (start > 2) pages.push('ellipsis')
  for (let p = start; p <= end; p++) {
    pages.push(p)
  }
  if (end < totalPages - 1) pages.push('ellipsis')
  pages.push(totalPages)

  return pages
}

export function Pagination({
  page,
  pageSize,
  total,
  onPageChange,
  onPageSizeChange,
}: PaginationProps) {
  const safeSize = Math.max(1, Math.min(15, pageSize))
  const totalPages = Math.max(1, Math.ceil(total / safeSize))
  const currentPage = Math.max(1, Math.min(page, totalPages))
  const startItem = total === 0 ? 0 : (currentPage - 1) * safeSize + 1
  const endItem = Math.min(total, currentPage * safeSize)
  const pageNumbers = buildPageNumbers(currentPage, totalPages)

  return (
    <div className="flex flex-wrap items-center justify-between gap-4 border-t border-zinc-800/80 pt-4">
      <p className="text-xs text-zinc-400">
        {total > 0 ? `Showing ${startItem}–${endItem} of ${total}` : 'Showing 0 of 0'}
      </p>

      <nav aria-label="Pagination" className="flex items-center gap-1">
        <Button
          size="sm"
          variant="outline"
          disabled={currentPage <= 1}
          onClick={() => onPageChange(currentPage - 1)}
          aria-label="Previous page"
        >
          <ChevronLeft className="h-4 w-4" />
          Prev
        </Button>

        {pageNumbers.map((item, idx) =>
          item === 'ellipsis' ? (
            <span key={`e-${idx}`} className="px-2 text-xs text-zinc-500">
              …
            </span>
          ) : (
            <button
              key={item}
              type="button"
              aria-label={`Page ${item}`}
              aria-current={item === currentPage ? 'page' : undefined}
              onClick={() => onPageChange(item)}
              className={cn(
                'h-8 min-w-8 rounded-lg px-2 text-xs font-medium transition-colors cursor-pointer',
                item === currentPage
                  ? 'bg-indigo-500 text-white'
                  : 'text-zinc-300 hover:bg-zinc-800 hover:text-white',
              )}
            >
              {item}
            </button>
          ),
        )}

        <Button
          size="sm"
          variant="outline"
          disabled={currentPage >= totalPages}
          onClick={() => onPageChange(currentPage + 1)}
          aria-label="Next page"
        >
          Next
          <ChevronRight className="h-4 w-4" />
        </Button>
      </nav>

      <label className="flex items-center gap-2 text-xs text-zinc-400">
        <span>Per page</span>
        <select
          aria-label="Photos per page"
          value={safeSize}
          onChange={(e) => onPageSizeChange(Number(e.target.value))}
          className="h-8 rounded-lg border border-zinc-700 bg-zinc-900 px-2 text-xs text-zinc-100 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/40 cursor-pointer"
        >
          {PAGE_SIZE_OPTIONS.map((n) => (
            <option key={n} value={n}>
              {n}
            </option>
          ))}
        </select>
      </label>
    </div>
  )
}
