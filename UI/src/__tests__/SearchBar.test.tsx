import { describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { SearchBar, extractCurrentSegment, replaceCurrentSegment } from '@/components/SearchBar'
import * as searchModule from '@/api/search'

function renderWithQuery(ui: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>)
}

describe('SearchBar', () => {
  it('extracts and replaces only the active segment after separators', () => {
    expect(extractCurrentSegment('mary and pa')).toBe('pa')
    expect(replaceCurrentSegment('mary and pa', 'Paul')).toBe('mary and Paul')
    expect(replaceCurrentSegment('ma', 'Mary')).toBe('Mary')
    expect(replaceCurrentSegment('mary, pa', 'Paul')).toBe('mary, Paul')
  })

  it('shows autocomplete and removes filter chip', async () => {
    vi.spyOn(searchModule.searchApi, 'autocompletePeople').mockResolvedValue({
      items: [{ id: 'per1', display_name: 'Paul', normalized_name: 'paul', photo_count: 3 }],
    })
    const onQueryChange = vi.fn()
    const onSubmit = vi.fn()
    const user = userEvent.setup()

    renderWithQuery(
      <SearchBar
        query="mary and pa"
        parsedNames={['mary', 'paul']}
        onQueryChange={onQueryChange}
        onSubmit={onSubmit}
      />,
    )

    const input = screen.getByLabelText('Search photos by person names')
    await user.click(input)

    await waitFor(() => expect(screen.getByText('Paul')).toBeInTheDocument())
    await user.click(screen.getByText('Paul'))
    expect(onQueryChange).toHaveBeenCalledWith('mary and Paul')
    expect(onSubmit).toHaveBeenCalledWith('mary and Paul')

    await user.click(screen.getByLabelText('Remove mary filter'))
    expect(onQueryChange).toHaveBeenCalledWith('paul')
    expect(onSubmit).toHaveBeenCalledWith('paul')
  })
})
