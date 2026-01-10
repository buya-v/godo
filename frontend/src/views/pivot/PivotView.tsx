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
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Button,
  Grid,
  Chip,
} from '@mui/material'
import { Refresh, Download, TableChart } from '@mui/icons-material'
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
  const [rowFields, setRowFields] = useState<string[]>([])
  const [colFields, setColFields] = useState<string[]>([])
  const [measures, setMeasures] = useState<string[]>([])
  const [availableFields, setAvailableFields] = useState<string[]>([])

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
        // Default to count, but could be sum, avg, etc.
        aggregates[measure] = 'count'
      })

      // For now, use a simple approach: load all data and aggregate client-side
      // In a full implementation, this would use a read_group API endpoint
      const response = await modelService.searchReadWithCount(model, {
        domain,
        limit: 1000, // Load more data for pivot
        offset: 0,
      })

      // Simple client-side aggregation
      const aggregated: Record<string, PivotData> = {}
      
      response.records.forEach(record => {
        // Build key from row fields
        const rowKey = rowFields.map(f => String(record[f] || '')).join('|')
        const colKey = colFields.length > 0 
          ? colFields.map(f => String(record[f] || '')).join('|')
          : 'Total'
        
        const key = `${rowKey}::${colKey}`
        
        if (!aggregated[key]) {
          aggregated[key] = {
            ...rowFields.reduce((acc, f) => ({ ...acc, [f]: record[f] }), {}),
            ...colFields.reduce((acc, f) => ({ ...acc, [f]: record[f] }), {}),
            ...measures.reduce((acc, m) => ({ ...acc, [m]: 0 }), {}),
          }
        }
        
        // Aggregate measures
        measures.forEach(measure => {
          const value = record[measure]
          if (typeof value === 'number') {
            aggregated[key][measure] = (aggregated[key][measure] || 0) + value
          } else {
            aggregated[key][measure] = (aggregated[key][measure] || 0) + 1
          }
        })
      })

      setData(Object.values(aggregated))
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

  // Export to CSV
  const exportToCsv = () => {
    if (data.length === 0) return

    const headers = [...rowFields, ...colFields, ...measures]
    const csvContent = [
      headers.join(','),
      ...data.map(row =>
        headers.map(h => {
          const value = row[h]
          // Escape values containing commas or quotes
          if (typeof value === 'string' && (value.includes(',') || value.includes('"'))) {
            return `"${value.replace(/"/g, '""')}"`
          }
          return value ?? ''
        }).join(',')
      )
    ].join('\n')

    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' })
    const link = document.createElement('a')
    link.href = URL.createObjectURL(blob)
    link.download = `${model}_pivot_${new Date().toISOString().split('T')[0]}.csv`
    link.click()
    URL.revokeObjectURL(link.href)
  }

  // Export to Excel (XLSX format)
  const exportToExcel = () => {
    if (data.length === 0) return

    const headers = [...rowFields, ...colFields, ...measures]

    // Create XML-based Excel file (Excel 2003 XML format - widely compatible)
    const xmlHeader = '<?xml version="1.0"?><?mso-application progid="Excel.Sheet"?>'
    const workbook = `
<Workbook xmlns="urn:schemas-microsoft-com:office:spreadsheet"
 xmlns:ss="urn:schemas-microsoft-com:office:spreadsheet">
 <Styles>
  <Style ss:ID="Header">
   <Font ss:Bold="1"/>
   <Interior ss:Color="#CCCCCC" ss:Pattern="Solid"/>
  </Style>
  <Style ss:ID="Number">
   <NumberFormat ss:Format="#,##0.00"/>
  </Style>
 </Styles>
 <Worksheet ss:Name="Pivot Data">
  <Table>
   <Row>
    ${headers.map(h => `<Cell ss:StyleID="Header"><Data ss:Type="String">${escapeXml(h)}</Data></Cell>`).join('')}
   </Row>
   ${data.map(row => `
   <Row>
    ${headers.map(h => {
      const value = row[h]
      if (typeof value === 'number') {
        return `<Cell ss:StyleID="Number"><Data ss:Type="Number">${value}</Data></Cell>`
      }
      return `<Cell><Data ss:Type="String">${escapeXml(String(value ?? ''))}</Data></Cell>`
    }).join('')}
   </Row>
   `).join('')}
  </Table>
 </Worksheet>
</Workbook>`

    const blob = new Blob([xmlHeader + workbook], {
      type: 'application/vnd.ms-excel;charset=utf-8;'
    })
    const link = document.createElement('a')
    link.href = URL.createObjectURL(blob)
    link.download = `${model}_pivot_${new Date().toISOString().split('T')[0]}.xls`
    link.click()
    URL.revokeObjectURL(link.href)
  }

  // Helper to escape XML special characters
  const escapeXml = (str: string): string => {
    return str
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&apos;')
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
      <Box display="flex" justifyContent="space-between" alignItems="center" mb={3}>
        <Typography variant="h6">Pivot View: {model}</Typography>
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button
            startIcon={<Refresh />}
            onClick={loadPivotData}
            variant="outlined"
            size="small"
          >
            Refresh
          </Button>
          <Button
            startIcon={<TableChart />}
            onClick={exportToCsv}
            variant="outlined"
            size="small"
            disabled={data.length === 0}
          >
            Export CSV
          </Button>
          <Button
            startIcon={<Download />}
            onClick={exportToExcel}
            variant="contained"
            size="small"
            disabled={data.length === 0}
          >
            Export Excel
          </Button>
        </Box>
      </Box>

      <Grid container spacing={2} mb={3}>
        <Grid item xs={12} md={4}>
          <FormControl fullWidth>
            <InputLabel>Row Fields</InputLabel>
            <Select
              multiple
              value={rowFields}
              onChange={(e) => {
                const value = e.target.value as string[]
                setRowFields(value)
              }}
              renderValue={(selected) => (
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                  {selected.map((value) => (
                    <Chip key={value} label={value} size="small" />
                  ))}
                </Box>
              )}
            >
              {availableFields
                .filter(f => !colFields.includes(f) && !measures.includes(f))
                .map((field) => (
                  <MenuItem key={field} value={field}>
                    {field}
                  </MenuItem>
                ))}
            </Select>
          </FormControl>
        </Grid>

        <Grid item xs={12} md={4}>
          <FormControl fullWidth>
            <InputLabel>Column Fields</InputLabel>
            <Select
              multiple
              value={colFields}
              onChange={(e) => {
                const value = e.target.value as string[]
                setColFields(value)
              }}
              renderValue={(selected) => (
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                  {selected.map((value) => (
                    <Chip key={value} label={value} size="small" />
                  ))}
                </Box>
              )}
            >
              {availableFields
                .filter(f => !rowFields.includes(f) && !measures.includes(f))
                .map((field) => (
                  <MenuItem key={field} value={field}>
                    {field}
                  </MenuItem>
                ))}
            </Select>
          </FormControl>
        </Grid>

        <Grid item xs={12} md={4}>
          <FormControl fullWidth>
            <InputLabel>Measures</InputLabel>
            <Select
              multiple
              value={measures}
              onChange={(e) => {
                const value = e.target.value as string[]
                setMeasures(value)
              }}
              renderValue={(selected) => (
                <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                  {selected.map((value) => (
                    <Chip key={value} label={value} size="small" />
                  ))}
                </Box>
              )}
            >
              {availableFields
                .filter(f => !rowFields.includes(f) && !colFields.includes(f))
                .map((field) => (
                  <MenuItem key={field} value={field}>
                    {field}
                  </MenuItem>
                ))}
            </Select>
          </FormControl>
        </Grid>
      </Grid>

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
                    {measure} (count)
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
                  {measures.map((measure) => (
                    <TableCell key={measure} align="right">
                      {typeof row[measure] === 'number' ? locale.formatNumber(row[measure]) : String(row[measure] || 0)}
                    </TableCell>
                  ))}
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
