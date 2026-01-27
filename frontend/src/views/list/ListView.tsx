import React, { useState, useEffect, useCallback, useRef, useMemo } from 'react'
import {
  Box,
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TablePagination,
  TableSortLabel,
  Checkbox,
  IconButton,
  Tooltip,
  Typography,
  CircularProgress,
  ToggleButton,
  ToggleButtonGroup,
  Toolbar,
  alpha,
} from '@mui/material'
import {
  ViewList as ViewListIcon,
  ViewStream as ViewStreamIcon,
  Refresh as RefreshIcon,
  Delete as DeleteIcon,
} from '@mui/icons-material'
import { FixedSizeList, ListChildComponentProps } from 'react-window'
import { modelService, ModelRecord } from '@/services/model/modelService'
import { locale } from '@/i18n/locale'

interface ListViewProps {
  model: string
  viewId?: number
  domain?: any[]
  context?: { [key: string]: any }
  onRowClick?: (record: ModelRecord) => void
  onSelectionChange?: (selectedIds: number[]) => void
}

type ViewMode = 'paginated' | 'virtual'
type SortDirection = 'asc' | 'desc'

interface SortConfig {
  field: string
  direction: SortDirection
}

// Constants
const ROW_HEIGHT = 52
const VIRTUAL_SCROLL_HEIGHT = 600
const DEFAULT_PAGE_SIZE = 25
const VIRTUAL_SCROLL_THRESHOLD = 100

const ListView: React.FC<ListViewProps> = ({
  model,
  domain,
  onRowClick,
  onSelectionChange,
}) => {
  // State
  const [records, setRecords] = useState<ModelRecord[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [page, setPage] = useState(0)
  const [rowsPerPage, setRowsPerPage] = useState(DEFAULT_PAGE_SIZE)
  const [total, setTotal] = useState(0)
  const [viewMode, setViewMode] = useState<ViewMode>('paginated')
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set())
  const [sortConfig, setSortConfig] = useState<SortConfig | null>(null)
  const [columns, setColumns] = useState<string[]>([])

  // Refs
  const containerRef = useRef<HTMLDivElement>(null)
  const listRef = useRef<FixedSizeList>(null)

  // Memoize domain for stable dependency
  const domainKey = useMemo(() => JSON.stringify(domain), [domain])

  // Load records
  const loadRecords = useCallback(async () => {
    try {
      setLoading(true)
      setError(null)

      const params: {
        domain: any[] | undefined
        limit: number
        offset: number
        order?: string
      } = {
        domain,
        limit: viewMode === 'virtual' ? 1000 : rowsPerPage,
        offset: viewMode === 'virtual' ? 0 : page * rowsPerPage,
      }

      // Add sorting
      if (sortConfig) {
        params.order = `${sortConfig.field} ${sortConfig.direction}`
      }

      const response = await modelService.searchReadWithCount(model, params)
      setRecords(response.records)
      setTotal(response.count)

      // Set columns from first record
      if (response.records.length > 0) {
        const cols = Object.keys(response.records[0]).filter(
          (key) => key !== 'id' && !key.startsWith('_')
        )
        setColumns(cols)
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : 'Failed to load records'
      setError(message)
      console.error('Failed to load records:', err)
    } finally {
      setLoading(false)
    }
  }, [model, domainKey, page, rowsPerPage, viewMode, sortConfig])

  useEffect(() => {
    loadRecords()
  }, [loadRecords])

  // Notify parent of selection changes
  useEffect(() => {
    onSelectionChange?.(Array.from(selectedIds))
  }, [selectedIds, onSelectionChange])

  // Handlers
  const handleChangePage = (_event: unknown, newPage: number) => {
    setPage(newPage)
  }

  const handleChangeRowsPerPage = (event: React.ChangeEvent<HTMLInputElement>) => {
    const newRowsPerPage = parseInt(event.target.value, 10)
    setRowsPerPage(newRowsPerPage)
    setPage(0)

    // Auto-switch to virtual mode for large page sizes
    if (newRowsPerPage >= VIRTUAL_SCROLL_THRESHOLD && viewMode === 'paginated') {
      setViewMode('virtual')
    }
  }

  const handleViewModeChange = (
    _event: React.MouseEvent<HTMLElement>,
    newMode: ViewMode | null
  ) => {
    if (newMode) {
      setViewMode(newMode)
      setPage(0)
    }
  }

  const handleSort = (field: string) => {
    setSortConfig((prev) => {
      if (prev?.field === field) {
        return prev.direction === 'asc'
          ? { field, direction: 'desc' }
          : null
      }
      return { field, direction: 'asc' }
    })
  }

  const handleSelectAll = (event: React.ChangeEvent<HTMLInputElement>) => {
    if (event.target.checked) {
      setSelectedIds(new Set(records.map((r) => r.id)))
    } else {
      setSelectedIds(new Set())
    }
  }

  const handleSelectRow = (id: number) => {
    setSelectedIds((prev) => {
      const next = new Set(prev)
      if (next.has(id)) {
        next.delete(id)
      } else {
        next.add(id)
      }
      return next
    })
  }

  const handleRowClick = (record: ModelRecord) => {
    onRowClick?.(record)
  }

  const handleRefresh = () => {
    loadRecords()
  }

  // Format cell value for display
  const formatCellValue = (value: unknown): string => {
    if (value === null || value === undefined) return ''
    if (typeof value === 'boolean') return value ? 'Yes' : 'No'
    if (Array.isArray(value)) {
      // Handle Many2one [id, name] format
      if (value.length === 2 && typeof value[0] === 'number') {
        return String(value[1])
      }
      return value.join(', ')
    }
    if (typeof value === 'object') return JSON.stringify(value)
    return String(value)
  }

  // Virtual row renderer
  const VirtualRow = ({ index, style }: ListChildComponentProps) => {
    const record = records[index]
    if (!record) return null

    const isSelected = selectedIds.has(record.id)

    return (
      <TableRow
        component="div"
        hover
        selected={isSelected}
        onClick={() => handleRowClick(record)}
        style={{
          ...style,
          display: 'flex',
          alignItems: 'center',
          borderBottom: '1px solid rgba(224, 224, 224, 1)',
          cursor: onRowClick ? 'pointer' : 'default',
        }}
      >
        <TableCell
          component="div"
          padding="checkbox"
          style={{ flex: '0 0 50px', display: 'flex', alignItems: 'center' }}
        >
          <Checkbox
            checked={isSelected}
            onClick={(e) => e.stopPropagation()}
            onChange={() => handleSelectRow(record.id)}
            size="small"
          />
        </TableCell>
        {columns.map((col) => (
          <TableCell
            component="div"
            key={col}
            style={{
              flex: 1,
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
              display: 'flex',
              alignItems: 'center',
            }}
          >
            {formatCellValue(record[col])}
          </TableCell>
        ))}
      </TableRow>
    )
  }

  // Render loading state
  if (loading && records.length === 0) {
    return (
      <Paper sx={{ p: 4 }}>
        <Box display="flex" justifyContent="center" alignItems="center" minHeight="200px">
          <CircularProgress />
        </Box>
      </Paper>
    )
  }

  // Render error state
  if (error) {
    return (
      <Paper sx={{ p: 4 }}>
        <Box display="flex" flexDirection="column" alignItems="center" gap={2}>
          <Typography color="error">{error}</Typography>
          <IconButton onClick={handleRefresh} color="primary">
            <RefreshIcon />
          </IconButton>
        </Box>
      </Paper>
    )
  }

  // Render empty state
  if (records.length === 0) {
    return (
      <Paper sx={{ p: 4 }}>
        <Typography color="text.secondary" align="center">
          No records found
        </Typography>
      </Paper>
    )
  }

  const numSelected = selectedIds.size

  return (
    <Paper>
      {/* Toolbar */}
      <Toolbar
        sx={{
          pl: { sm: 2 },
          pr: { xs: 1, sm: 1 },
          ...(numSelected > 0 && {
            bgcolor: (theme) =>
              alpha(theme.palette.primary.main, theme.palette.action.activatedOpacity),
          }),
        }}
      >
        {numSelected > 0 ? (
          <Typography sx={{ flex: '1 1 100%' }} color="inherit" variant="subtitle1">
            {numSelected} selected
          </Typography>
        ) : (
          <Typography sx={{ flex: '1 1 100%' }} variant="h6">
            {locale.formatNumber(total)} records
          </Typography>
        )}

        {numSelected > 0 ? (
          <Tooltip title="Delete">
            <IconButton>
              <DeleteIcon />
            </IconButton>
          </Tooltip>
        ) : (
          <Box display="flex" alignItems="center" gap={1}>
            <Tooltip title="Refresh">
              <IconButton onClick={handleRefresh} disabled={loading}>
                <RefreshIcon />
              </IconButton>
            </Tooltip>
            <ToggleButtonGroup
              value={viewMode}
              exclusive
              onChange={handleViewModeChange}
              size="small"
            >
              <ToggleButton value="paginated">
                <Tooltip title="Paginated view">
                  <ViewListIcon fontSize="small" />
                </Tooltip>
              </ToggleButton>
              <ToggleButton value="virtual">
                <Tooltip title="Virtual scroll (for large datasets)">
                  <ViewStreamIcon fontSize="small" />
                </Tooltip>
              </ToggleButton>
            </ToggleButtonGroup>
          </Box>
        )}
      </Toolbar>

      {/* Table */}
      <TableContainer ref={containerRef}>
        {viewMode === 'virtual' ? (
          // Virtual scrolling mode
          <Box>
            {/* Fixed header */}
            <Table component="div" sx={{ tableLayout: 'fixed' }}>
              <TableHead component="div">
                <TableRow component="div" sx={{ display: 'flex' }}>
                  <TableCell
                    component="div"
                    padding="checkbox"
                    sx={{ flex: '0 0 50px' }}
                  >
                    <Checkbox
                      indeterminate={numSelected > 0 && numSelected < records.length}
                      checked={records.length > 0 && numSelected === records.length}
                      onChange={handleSelectAll}
                      size="small"
                    />
                  </TableCell>
                  {columns.map((col) => (
                    <TableCell
                      component="div"
                      key={col}
                      sx={{ flex: 1 }}
                      sortDirection={sortConfig?.field === col ? sortConfig.direction : false}
                    >
                      <TableSortLabel
                        active={sortConfig?.field === col}
                        direction={sortConfig?.field === col ? sortConfig.direction : 'asc'}
                        onClick={() => handleSort(col)}
                      >
                        {col}
                      </TableSortLabel>
                    </TableCell>
                  ))}
                </TableRow>
              </TableHead>
            </Table>

            {/* Virtualized body */}
            <FixedSizeList
              ref={listRef}
              height={VIRTUAL_SCROLL_HEIGHT}
              width="100%"
              itemCount={records.length}
              itemSize={ROW_HEIGHT}
              overscanCount={5}
            >
              {VirtualRow}
            </FixedSizeList>

            {/* Virtual scroll info */}
            <Box sx={{ p: 1, borderTop: 1, borderColor: 'divider' }}>
              <Typography variant="caption" color="text.secondary">
                Showing {locale.formatNumber(records.length)} of {locale.formatNumber(total)} records
                {records.length < total && ' (scroll to load more)'}
              </Typography>
            </Box>
          </Box>
        ) : (
          // Paginated mode (original)
          <Table>
            <TableHead>
              <TableRow>
                <TableCell padding="checkbox">
                  <Checkbox
                    indeterminate={numSelected > 0 && numSelected < records.length}
                    checked={records.length > 0 && numSelected === records.length}
                    onChange={handleSelectAll}
                    size="small"
                  />
                </TableCell>
                {columns.map((col) => (
                  <TableCell
                    key={col}
                    sortDirection={sortConfig?.field === col ? sortConfig.direction : false}
                  >
                    <TableSortLabel
                      active={sortConfig?.field === col}
                      direction={sortConfig?.field === col ? sortConfig.direction : 'asc'}
                      onClick={() => handleSort(col)}
                    >
                      {col}
                    </TableSortLabel>
                  </TableCell>
                ))}
              </TableRow>
            </TableHead>
            <TableBody>
              {records.map((record) => {
                const isSelected = selectedIds.has(record.id)
                return (
                  <TableRow
                    key={record.id}
                    hover
                    selected={isSelected}
                    onClick={() => handleRowClick(record)}
                    sx={{ cursor: onRowClick ? 'pointer' : 'default' }}
                  >
                    <TableCell padding="checkbox">
                      <Checkbox
                        checked={isSelected}
                        onClick={(e) => e.stopPropagation()}
                        onChange={() => handleSelectRow(record.id)}
                        size="small"
                      />
                    </TableCell>
                    {columns.map((col) => (
                      <TableCell key={col}>{formatCellValue(record[col])}</TableCell>
                    ))}
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        )}
      </TableContainer>

      {/* Pagination (only in paginated mode) */}
      {viewMode === 'paginated' && (
        <TablePagination
          component="div"
          count={total}
          page={page}
          onPageChange={handleChangePage}
          rowsPerPage={rowsPerPage}
          onRowsPerPageChange={handleChangeRowsPerPage}
          rowsPerPageOptions={[10, 25, 50, 100]}
        />
      )}
    </Paper>
  )
}

export default ListView
