import { describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { PeoplePage } from '@/pages/PeoplePage'
import { peopleApi } from '@/api/people'

describe('PeoplePage', () => {
  it('deletes a person after confirmation dialog', async () => {
    vi.spyOn(peopleApi, 'list').mockResolvedValue({
      items: [{ id: 'per_1', display_name: 'Mary', normalized_name: 'mary', photo_count: 2 }],
    })
    const deleteSpy = vi.spyOn(peopleApi, 'delete').mockResolvedValueOnce(undefined)

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const user = userEvent.setup()

    render(
      <MemoryRouter>
        <QueryClientProvider client={qc}>
          <PeoplePage />
        </QueryClientProvider>
      </MemoryRouter>,
    )

    await waitFor(() => expect(screen.getByLabelText('Delete Mary')).toBeInTheDocument())
    await user.click(screen.getByLabelText('Delete Mary'))

    expect(screen.getByText(/Delete “Mary”\?/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Delete Person' }))

    await waitFor(() => expect(deleteSpy).toHaveBeenCalledWith('per_1'))
  })
})
