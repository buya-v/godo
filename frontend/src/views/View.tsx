import React, { Suspense, lazy } from 'react'
import { Box, CircularProgress } from '@mui/material'

// Eager load common views (form and list are used most frequently)
import FormView from './form/FormView'
import ListView from './list/ListView'

// Lazy load specialized views with heavy dependencies
const KanbanView = lazy(() => import('./kanban/KanbanView'))  // @dnd-kit
const CalendarView = lazy(() => import('./calendar/CalendarView'))  // date-fns
const GraphView = lazy(() => import('./graph/GraphView'))  // recharts
const PivotView = lazy(() => import('./pivot/PivotView'))
const GanttView = lazy(() => import('./gantt/GanttView'))  // date-fns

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

  // Loading fallback for lazy-loaded views
  const ViewLoader = (
    <Box display="flex" justifyContent="center" alignItems="center" minHeight="400px">
      <CircularProgress />
    </Box>
  )

  switch (type) {
    case 'form':
      return <FormView {...commonProps} />
    case 'list':
      return <ListView {...commonProps} />
    case 'kanban':
      return <Suspense fallback={ViewLoader}><KanbanView {...commonProps} /></Suspense>
    case 'calendar':
      return <Suspense fallback={ViewLoader}><CalendarView {...commonProps} /></Suspense>
    case 'graph':
      return <Suspense fallback={ViewLoader}><GraphView {...commonProps} /></Suspense>
    case 'pivot':
      return <Suspense fallback={ViewLoader}><PivotView {...commonProps} /></Suspense>
    case 'gantt':
      return <Suspense fallback={ViewLoader}><GanttView {...commonProps} /></Suspense>
    default:
      return <div>Unknown view type: {type}</div>
  }
}

export default View

