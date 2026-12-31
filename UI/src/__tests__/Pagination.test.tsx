import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Pagination } from '@/components/Pagination'

describe('Pagination', () => {
  it('displays item ranges across first, middle, and last pages', () => {
    const onPageChange = vi.fn()
    const onPageSizeChange = vi.fn()

    const { rerender } = render(
      <Pagination
        page={1}
        pageSize={15}
        total={40}
        onPageChange={onPageChange}
        onPageSizeChange={onPageSizeChange}
      />,
    )
    expect(screen.getByText('Showing 1–15 of 40')).toBeInTheDocument()
    expect(screen.getByLabelText('Previous page')).toBeDisabled()
    expect(screen.getByLabelText('Next page')).toBeEnabled()

    rerender(
      <Pagination
        page={2}
        pageSize={15}
        total={40}
        onPageChange={onPageChange}
        onPageSizeChange={onPageSizeChange}
      />,
    )
    expect(screen.getByText('Showing 16–30 of 40')).toBeInTheDocument()
    expect(screen.getByLabelText('Previous page')).toBeEnabled()
    expect(screen.getByLabelText('Next page')).toBeEnabled()

    rerender(
      <Pagination
        page={3}
        pageSize={15}
        total={40}
        onPageChange={onPageChange}
        onPageSizeChange={onPageSizeChange}
      />,
    )
    expect(screen.getByText('Showing 31–40 of 40')).toBeInTheDocument()
    expect(screen.getByLabelText('Next page')).toBeDisabled()
  })

  it('calls onPageChange and offers page size options 1 through 15', async () => {
    const onPageChange = vi.fn()
    const onPageSizeChange = vi.fn()
    const user = userEvent.setup()

    render(
      <Pagination
        page={1}
        pageSize={15}
        total={40}
        onPageChange={onPageChange}
        onPageSizeChange={onPageSizeChange}
      />,
    )

    await user.click(screen.getByLabelText('Next page'))
    expect(onPageChange).toHaveBeenCalledWith(2)

    await user.click(screen.getByLabelText('Page 3'))
    expect(onPageChange).toHaveBeenCalledWith(3)

    const select = screen.getByLabelText('Photos per page') as HTMLSelectElement
    expect(Array.from(select.options).map((o) => Number(o.value))).toEqual(
      Array.from({ length: 15 }, (_, i) => i + 1),
    )

    await user.selectOptions(select, '5')
    expect(onPageSizeChange).toHaveBeenCalledWith(5)
  })
})
