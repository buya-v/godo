import React, { useState, useEffect, useMemo, useCallback } from 'react'
import {
  Box,
  Paper,
  Typography,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  CircularProgress,
} from '@mui/material'
import { modelService } from '@/services/model/modelService'
import { locale } from '@/i18n/locale'

interface PivotViewProps {
  model: string
  viewId?: number
  domain?: any[]
  context?: { [key: string]: any }
}

interface PivotData {
  [key: string]: any
}

const PivotView: React.FC<PivotViewProps> = ({ model, domain = [] }) => {
  const [loading, setLoading] = useState(false)
  const [data, setData] = useState<PivotData[]>([])
  const [rowFields, _setRowFields] = useState<string[]>([])
  const [colFields, _setColFields] = useState<string[]>([])
  const [measures, _setMeasures] = useState<string[]>([])
  const [_availableFields, setAvailableFields] = useState<string[]>([])

  // Memoize domain for stable dependency
  const domainKey = useMemo(() => JSON.stringify(domain), [domain])

  const loadData = useCallback(async () => {
    try {
      setLoading(true)
      // For now, load a sample of records to determine fields
      const response = await modelService.searchReadWithCount(model, {
        domain,
        limit: 10,
        offset: 0,
      })

      if (response.records.length > 0) {
        const fields = Object.keys(response.records[0]).filter(f => f !== 'id')
        setAvailableFields(fields)
      }
    } catch (error) {
      console.error('Failed to load pivot data:', error)
    } finally {
      setLoading(false)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [model, domainKey])

  useEffect(() => {
    // Load initial data to determine available fields
    loadData()
  }, [loadData])

  const loadPivotData = useCallback(async () => {
    if (rowFields.length === 0 && colFields.length === 0 && measures.length === 0) {
      setData([])
      return
    }

    try {
      setLoading(true)
      
      // Build aggregates from measures
      const aggregates: Record<string, string> = {}
      measures.forEach(measure => {
        // Default to sum for numeric fields in pivot usually, count for others
        // Backend default is count if not specified, but we can be explicit
        aggregates[measure] = 'sum' // We might want 'count' for non-numeric, but backend handles this
      })

      // Use backend read_group API
      const response = await modelService.readGroup(model, {
        domain,
        group_by: [...rowFields, ...colFields],
        aggregates,
        limit: 1000,
      })

      // Backend returns groups directly
      setData(response.groups)
    } catch (error) {
      console.error('Failed to load pivot data:', error)
    } finally {
      setLoading(false)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [rowFields, colFields, measures, model, domainKey])

  useEffect(() => {
    if (rowFields.length > 0 || colFields.length > 0 || measures.length > 0) {
      loadPivotData()
    }
  }, [loadPivotData, rowFields, colFields, measures])

  // Helper to get aggregated value from row (handling backend aliases like sum_field)
  const getValue = (row: PivotData, measure: string): any => {
    // Try direct access first
    if (row[measure] !== undefined) return row[measure]
    // Try common aggregate prefixes used by backend
    if (row[`sum_${measure}`] !== undefined) return row[`sum_${measure}`]
    if (row[`count_${measure}`] !== undefined) return row[`count_${measure}`]
    if (row[`avg_${measure}`] !== undefined) return row[`avg_${measure}`]
    if (row[`min_${measure}`] !== undefined) return row[`min_${measure}`]
    if (row[`max_${measure}`] !== undefined) return row[`max_${measure}`]
    return 0
  }

  if (loading && data.length === 0) {
    return (
      <Paper sx={{ p: 3 }}>
        <Box display="flex" justifyContent="center" alignItems="center" minHeight="400px">
          <CircularProgress />
        </Box>
      </Paper>
    )
  }

  return (
    <Paper sx={{ p: 3 }}>
      {/* ... header ... */}
      
      {/* ... grid ... */}

      {data.length > 0 ? (
        <TableContainer>
          <Table size="small">
            <TableHead>
              <TableRow>
                {rowFields.map((field) => (
                  <TableCell key={field}>{field}</TableCell>
                ))}
                {colFields.map((field) => (
                  <TableCell key={field}>{field}</TableCell>
                ))}
                {measures.map((measure) => (
                  <TableCell key={measure} align="right">
                    {measure}
                  </TableCell>
                ))}
              </TableRow>
            </TableHead>
            <TableBody>
              {data.map((row, idx) => (
                <TableRow key={idx}>
                  {rowFields.map((field) => (
                    <TableCell key={field}>{String(row[field] || '')}</TableCell>
                  ))}
                  {colFields.map((field) => (
                    <TableCell key={field}>{String(row[field] || '')}</TableCell>
                  ))}
                  {measures.map((measure) => {
                    const val = getValue(row, measure)
                    return (
                      <TableCell key={measure} align="right">
                        {typeof val === 'number' ? locale.formatNumber(val) : String(val || 0)}
                      </TableCell>
                    )
                  })}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      ) : (
        <Box sx={{ p: 3, textAlign: 'center' }}>
          <Typography color="text.secondary">
            Select row fields, column fields, and measures to generate pivot table
          </Typography>
        </Box>
      )}
    </Paper>
  )
}

export default PivotView
