import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import ListView from './ListView'

// Mock the modelService
vi.mock('@/services/model/modelService', () => ({
  modelService: {
    searchReadWithCount: vi.fn(),
  },
}))

import { modelService } from '@/services/model/modelService'

describe('ListView', () => {
  const defaultProps = {
    model: 'res.partner',
    domain: [],
  }

  const mockRecords = [
    { id: 1, name: 'Partner 1', email: 'partner1@test.com' },
    { id: 2, name: 'Partner 2', email: 'partner2@test.com' },
    { id: 3, name: 'Partner 3', email: 'partner3@test.com' },
  ]

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('should show loading state initially', () => {
    vi.mocked(modelService.searchReadWithCount).mockImplementation(
      () => new Promise(() => {}) // Never resolves
    )

    render(<ListView {...defaultProps} />)

    expect(screen.getByRole('progressbar')).toBeInTheDocument()
  })

  it('should render records in a table after loading', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('Partner 1')).toBeInTheDocument()
      expect(screen.getByText('Partner 2')).toBeInTheDocument()
      expect(screen.getByText('Partner 3')).toBeInTheDocument()
    })
  })

  it('should show empty state when no records', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: [],
      count: 0,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('No records found')).toBeInTheDocument()
    })
  })

  it('should show error state with retry button', async () => {
    vi.mocked(modelService.searchReadWithCount).mockRejectedValue(
      new Error('Network error')
    )

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('Network error')).toBeInTheDocument()
    })
  })

  it('should display total record count', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 100,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('100 records')).toBeInTheDocument()
    })
  })

  it('should have view mode toggle buttons', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      // Find toggle buttons for paginated and virtual modes
      const toggleGroup = screen.getByRole('group')
      expect(toggleGroup).toBeInTheDocument()
    })
  })

  it('should have select all checkbox', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      // Find all checkboxes (header + rows)
      const checkboxes = screen.getAllByRole('checkbox')
      expect(checkboxes.length).toBeGreaterThanOrEqual(1)
    })
  })

  it('should select row when checkbox is clicked', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('Partner 1')).toBeInTheDocument()
    })

    // Get all checkboxes (first is select all, rest are row checkboxes)
    const checkboxes = screen.getAllByRole('checkbox')
    const firstRowCheckbox = checkboxes[1]

    fireEvent.click(firstRowCheckbox)

    await waitFor(() => {
      expect(screen.getByText('1 selected')).toBeInTheDocument()
    })
  })

  it('should select all rows when select all is clicked', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('Partner 1')).toBeInTheDocument()
    })

    // Get select all checkbox (first one)
    const checkboxes = screen.getAllByRole('checkbox')
    const selectAllCheckbox = checkboxes[0]

    fireEvent.click(selectAllCheckbox)

    await waitFor(() => {
      expect(screen.getByText('3 selected')).toBeInTheDocument()
    })
  })

  it('should call API with pagination params', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(modelService.searchReadWithCount).toHaveBeenCalledWith(
        'res.partner',
        expect.objectContaining({
          limit: 25, // DEFAULT_PAGE_SIZE
          offset: 0,
        })
      )
    })
  })

  it('should have pagination controls', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 100,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      // Check for rows per page selector
      expect(screen.getByText('Rows per page:')).toBeInTheDocument()
    })
  })

  it('should change page when pagination is clicked', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 100,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('Partner 1')).toBeInTheDocument()
    })

    // Clear previous calls
    vi.mocked(modelService.searchReadWithCount).mockClear()
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 100,
    })

    // Click next page button
    const nextPageButton = screen.getByLabelText('Go to next page')
    fireEvent.click(nextPageButton)

    await waitFor(() => {
      expect(modelService.searchReadWithCount).toHaveBeenCalledWith(
        'res.partner',
        expect.objectContaining({
          offset: 25, // Second page
        })
      )
    })
  })

  it('should have sortable columns', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      // Column headers should have TableSortLabel (look for column headers)
      const headers = screen.getAllByRole('columnheader')
      // Should have at least checkbox header + data columns
      expect(headers.length).toBeGreaterThan(1)
    })
  })

  it('should call onRowClick when row is clicked', async () => {
    const onRowClick = vi.fn()
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} onRowClick={onRowClick} />)

    await waitFor(() => {
      expect(screen.getByText('Partner 1')).toBeInTheDocument()
    })

    // Click on the row (not the checkbox)
    const row = screen.getByText('Partner 1').closest('tr')
    if (row) {
      fireEvent.click(row)
    }

    expect(onRowClick).toHaveBeenCalledWith(mockRecords[0])
  })

  it('should call onSelectionChange when selection changes', async () => {
    const onSelectionChange = vi.fn()
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} onSelectionChange={onSelectionChange} />)

    await waitFor(() => {
      expect(screen.getByText('Partner 1')).toBeInTheDocument()
    })

    // Click checkbox to select first row
    const checkboxes = screen.getAllByRole('checkbox')
    fireEvent.click(checkboxes[1])

    await waitFor(() => {
      expect(onSelectionChange).toHaveBeenCalledWith([1])
    })
  })

  it('should format boolean values correctly', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: [{ id: 1, name: 'Partner', active: true }],
      count: 1,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('Yes')).toBeInTheDocument()
    })
  })

  it('should format Many2one values correctly', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: [{ id: 1, name: 'Partner', company_id: [1, 'My Company'] }],
      count: 1,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('My Company')).toBeInTheDocument()
    })
  })

  it('should have refresh button', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('Partner 1')).toBeInTheDocument()
    })

    // Find refresh button by tooltip
    const refreshButton = screen.getByRole('button', { name: /refresh/i })
    expect(refreshButton).toBeInTheDocument()
  })

  it('should reload data when refresh is clicked', async () => {
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    render(<ListView {...defaultProps} />)

    await waitFor(() => {
      expect(screen.getByText('Partner 1')).toBeInTheDocument()
    })

    // Clear and setup new mock
    vi.mocked(modelService.searchReadWithCount).mockClear()
    vi.mocked(modelService.searchReadWithCount).mockResolvedValue({
      records: mockRecords,
      count: 3,
    })

    // Click refresh
    const refreshButton = screen.getByRole('button', { name: /refresh/i })
    fireEvent.click(refreshButton)

    await waitFor(() => {
      expect(modelService.searchReadWithCount).toHaveBeenCalled()
    })
  })
})
