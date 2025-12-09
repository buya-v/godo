import React from 'react'
import { Box, Paper, Typography } from '@mui/material'

interface PivotViewProps {
  model: string
  viewId?: number
  domain?: any[]
  context?: Record<string, any>
}

const PivotView: React.FC<PivotViewProps> = ({ model }) => {
  return (
    <Paper sx={{ p: 3 }}>
      <Typography variant="h6">Pivot View</Typography>
      <Box sx={{ mt: 2 }}>
        <Typography>Pivot view for {model}</Typography>
        {/* TODO: Implement pivot table */}
      </Box>
    </Paper>
  )
}

export default PivotView

