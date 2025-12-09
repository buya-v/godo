import React from 'react'
import { Box, Paper, Typography } from '@mui/material'

interface GraphViewProps {
  model: string
  viewId?: number
  domain?: any[]
  context?: Record<string, any>
}

const GraphView: React.FC<GraphViewProps> = ({ model }) => {
  return (
    <Paper sx={{ p: 3 }}>
      <Typography variant="h6">Graph View</Typography>
      <Box sx={{ mt: 2 }}>
        <Typography>Graph view for {model}</Typography>
        {/* TODO: Implement graph/chart */}
      </Box>
    </Paper>
  )
}

export default GraphView

