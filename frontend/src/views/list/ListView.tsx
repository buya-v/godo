import React, { useState, useEffect } from 'react'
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
} from '@mui/material'
import { modelService, Record as ModelRecord } from '@/services/model/modelService'

interface ListViewProps {
  model: string
  viewId?: number
  domain?: any[]
  context?: Record<string, any>
}

const ListView: React.FC<ListViewProps> = ({ model, domain }) => {
  const [records, setRecords] = useState<ModelRecord[]>([])
  const [loading, setLoading] = useState(true)
  const [page, setPage] = useState(0)
  const [rowsPerPage, setRowsPerPage] = useState(10)
  const [total, setTotal] = useState(0)

  useEffect(() => {
    loadRecords()
  }, [model, domain, page, rowsPerPage])

  const loadRecords = async () => {
    try {
      setLoading(true)
      const response = await modelService.searchReadWithCount(model, {
        domain,
        limit: rowsPerPage,
        offset: page * rowsPerPage,
      })
      setRecords(response.records)
      setTotal(response.count)
    } catch (error) {
      console.error('Failed to load records:', error)
    } finally {
      setLoading(false)
    }
  }

  const handleChangePage = (_event: unknown, newPage: number) => {
    setPage(newPage)
  }

  const handleChangeRowsPerPage = (event: React.ChangeEvent<HTMLInputElement>) => {
    setRowsPerPage(parseInt(event.target.value, 10))
    setPage(0)
  }

  if (loading) {
    return <Box>Loading...</Box>
  }

  if (records.length === 0) {
    return <Box>No records found</Box>
  }

  const columns = Object.keys(records[0] || {}).filter(key => key !== 'id')

  return (
    <Paper>
      <TableContainer>
        <Table>
          <TableHead>
            <TableRow>
              {columns.map((col) => (
                <TableCell key={col}>{col}</TableCell>
              ))}
            </TableRow>
          </TableHead>
          <TableBody>
            {records.map((record) => (
              <TableRow key={record.id}>
                {columns.map((col) => (
                  <TableCell key={col}>{String(record[col] || '')}</TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      <TablePagination
        component="div"
        count={total}
        page={page}
        onPageChange={handleChangePage}
        rowsPerPage={rowsPerPage}
        onRowsPerPageChange={handleChangeRowsPerPage}
      />
    </Paper>
  )
}

export default ListView

