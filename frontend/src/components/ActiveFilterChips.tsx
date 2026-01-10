import React from 'react';
import { Box, Chip, Typography, IconButton, Tooltip } from '@mui/material';
import { FilterAltOff } from '@mui/icons-material';

// Domain tuple: [field, operator, value]
export type DomainTuple = [string, string, any];
// Domain can include tuples and logical operators ('|', '&', '!')
export type Domain = (DomainTuple | string)[];

export interface ActiveFilterChipsProps {
  domain: Domain;
  onRemoveFilter: (index: number) => void;
  onClearAll: () => void;
  fieldLabels?: Record<string, string>; // Optional field name to label mapping
}

// Operator display names
const operatorLabels: Record<string, string> = {
  '=': 'is',
  '!=': 'is not',
  '>': '>',
  '<': '<',
  '>=': '>=',
  '<=': '<=',
  'like': 'contains',
  'ilike': 'contains',
  'not like': 'does not contain',
  'not ilike': 'does not contain',
  'in': 'in',
  'not in': 'not in',
  '=like': 'matches',
  '=ilike': 'matches',
  'child_of': 'child of',
  'parent_of': 'parent of',
};

// Format value for display
const formatValue = (value: any): string => {
  if (value === null || value === undefined) {
    return 'empty';
  }
  if (value === true) return 'Yes';
  if (value === false) return 'No';
  if (Array.isArray(value)) {
    if (value.length === 0) return 'empty';
    if (value.length <= 3) return value.join(', ');
    return `${value.slice(0, 2).join(', ')} +${value.length - 2} more`;
  }
  if (typeof value === 'object') {
    return JSON.stringify(value);
  }
  const str = String(value);
  // Truncate long values
  if (str.length > 30) {
    return str.substring(0, 27) + '...';
  }
  return str;
};

// Format field name for display
const formatFieldName = (field: string, fieldLabels?: Record<string, string>): string => {
  if (fieldLabels && fieldLabels[field]) {
    return fieldLabels[field];
  }
  // Convert snake_case to Title Case
  return field
    .split('_')
    .map(word => word.charAt(0).toUpperCase() + word.slice(1))
    .join(' ');
};

const ActiveFilterChips: React.FC<ActiveFilterChipsProps> = ({
  domain,
  onRemoveFilter,
  onClearAll,
  fieldLabels,
}) => {
  // Extract filter tuples from domain (skip logical operators)
  const filters: { tuple: DomainTuple; index: number }[] = [];
  domain.forEach((item, index) => {
    if (Array.isArray(item) && item.length === 3) {
      filters.push({ tuple: item as DomainTuple, index });
    }
  });

  if (filters.length === 0) {
    return null;
  }

  return (
    <Box
      sx={{
        display: 'flex',
        flexWrap: 'wrap',
        gap: 1,
        alignItems: 'center',
        px: 2,
        py: 1,
        bgcolor: 'action.hover',
        borderRadius: 1,
        mb: 1,
      }}
    >
      <Typography
        variant="body2"
        color="text.secondary"
        sx={{ mr: 1, fontWeight: 500 }}
      >
        Filters:
      </Typography>
      {filters.map(({ tuple, index }) => {
        const [field, operator, value] = tuple;
        const fieldLabel = formatFieldName(field, fieldLabels);
        const operatorLabel = operatorLabels[operator] || operator;
        const valueLabel = formatValue(value);

        return (
          <Chip
            key={index}
            label={
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                <Typography
                  component="span"
                  variant="body2"
                  sx={{ fontWeight: 600 }}
                >
                  {fieldLabel}
                </Typography>
                <Typography
                  component="span"
                  variant="body2"
                  color="text.secondary"
                >
                  {operatorLabel}
                </Typography>
                <Typography
                  component="span"
                  variant="body2"
                  sx={{ fontWeight: 500 }}
                >
                  {valueLabel}
                </Typography>
              </Box>
            }
            size="small"
            onDelete={() => onRemoveFilter(index)}
            sx={{
              bgcolor: 'background.paper',
              '& .MuiChip-deleteIcon': {
                color: 'text.secondary',
                '&:hover': {
                  color: 'error.main',
                },
              },
            }}
          />
        );
      })}
      {filters.length > 1 && (
        <Tooltip title="Clear all filters">
          <IconButton
            size="small"
            onClick={onClearAll}
            sx={{ ml: 1 }}
          >
            <FilterAltOff fontSize="small" />
          </IconButton>
        </Tooltip>
      )}
    </Box>
  );
};

export default ActiveFilterChips;
