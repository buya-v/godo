import React from 'react'
import { Box, CircularProgress } from '@mui/material'
import FormView from './form/FormView'
import ListView from './list/ListView'
import KanbanView from './kanban/KanbanView'
import CalendarView from './calendar/CalendarView'
import GraphView from './graph/GraphView'
import PivotView from './pivot/PivotView'
import GanttView from './gantt/GanttView'

export type ViewType = 'form' | 'list' | 'kanban' | 'calendar' | 'graph' | 'pivot' | 'gantt'

export interface ViewProps {
  model: string
  type: ViewType
  viewId?: number
  domain?: any[]
  context?: Record<string, any>
}

const View: React.FC<ViewProps> = ({ model, type, viewId, domain, context }) => {
  const [loading, setLoading] = React.useState(true)

  React.useEffect(() => {
    setLoading(false)
  }, [model, type, viewId])

  if (loading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center" minHeight="400px">
        <CircularProgress />
      </Box>
    )
  }

  const commonProps = {
    model,
    viewId,
    domain,
    context,
  }

  switch (type) {
    case 'form':
      return <FormView {...commonProps} />
    case 'list':
      return <ListView {...commonProps} />
    case 'kanban':
      return <KanbanView {...commonProps} />
    case 'calendar':
      return <CalendarView {...commonProps} />
    case 'graph':
      return <GraphView {...commonProps} />
    case 'pivot':
      return <PivotView {...commonProps} />
    case 'gantt':
      return <GanttView {...commonProps} />
    default:
      return <div>Unknown view type: {type}</div>
  }
}

export default View

