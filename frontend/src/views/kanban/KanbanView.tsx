import React from 'react'
import { Box, Paper, Typography } from '@mui/material'

interface KanbanViewProps {
  model: string
  viewId?: number
  domain?: any[]
  context?: Record<string, any>
}

const KanbanView: React.FC<KanbanViewProps> = ({ model }) => {
  return (
    <Paper sx={{ p: 3 }}>
      <Typography variant="h6">Kanban View</Typography>
      <Box sx={{ mt: 2 }}>
        <Typography>Kanban view for {model}</Typography>
        {/* TODO: Implement kanban board */}
      </Box>
    </Paper>
  )
}

export default KanbanView

