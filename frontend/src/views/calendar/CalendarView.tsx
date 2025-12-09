import React from 'react'
import { Box, Paper, Typography } from '@mui/material'

interface CalendarViewProps {
  model: string
  viewId?: number
  domain?: any[]
  context?: Record<string, any>
}

const CalendarView: React.FC<CalendarViewProps> = ({ model }) => {
  return (
    <Paper sx={{ p: 3 }}>
      <Typography variant="h6">Calendar View</Typography>
      <Box sx={{ mt: 2 }}>
        <Typography>Calendar view for {model}</Typography>
        {/* TODO: Implement calendar */}
      </Box>
    </Paper>
  )
}

export default CalendarView

