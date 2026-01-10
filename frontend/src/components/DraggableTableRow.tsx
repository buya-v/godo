import React from 'react';
import { useSortable } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { TableRow, TableCell, IconButton, Tooltip } from '@mui/material';
import { DragIndicator } from '@mui/icons-material';

interface DraggableTableRowProps {
  id: number;
  children: React.ReactNode;
  disabled?: boolean;
  selected?: boolean;
}

const DraggableTableRow: React.FC<DraggableTableRowProps> = ({
  id,
  children,
  disabled = false,
  selected = false,
}) => {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id, disabled });

  const style: React.CSSProperties = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.5 : 1,
    backgroundColor: isDragging ? 'rgba(0, 0, 0, 0.04)' : undefined,
    position: 'relative',
    zIndex: isDragging ? 1 : 0,
  };

  return (
    <TableRow
      ref={setNodeRef}
      style={style}
      hover
      role="checkbox"
      tabIndex={-1}
      selected={selected}
    >
      {/* Drag Handle Cell */}
      <TableCell padding="none" sx={{ width: 40, cursor: disabled ? 'default' : 'grab' }}>
        <Tooltip title={disabled ? 'Drag disabled' : 'Drag to reorder'}>
          <span>
            <IconButton
              size="small"
              {...attributes}
              {...listeners}
              disabled={disabled}
              sx={{
                cursor: disabled ? 'default' : 'grab',
                '&:active': { cursor: 'grabbing' },
                opacity: disabled ? 0.3 : 0.6,
                '&:hover': { opacity: disabled ? 0.3 : 1 },
              }}
            >
              <DragIndicator fontSize="small" />
            </IconButton>
          </span>
        </Tooltip>
      </TableCell>
      {children}
    </TableRow>
  );
};

export default DraggableTableRow;
