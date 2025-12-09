import React, { useState } from 'react';
import {
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Button,
  TextField,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Box,
  Typography,
  IconButton,
  Chip,
  Divider,
} from '@mui/material';
import { Add, Delete, Search, Clear } from '@mui/icons-material';

export interface FilterCondition {
  field: string;
  operator: string;
  value: string;
}

interface AdvancedSearchDialogProps {
  open: boolean;
  onClose: () => void;
  onApply: (domain: any[]) => void;
  fields: Array<{ name: string; label: string; type: string }>;
  currentDomain?: any[];
}

const operators = [
  { value: '=', label: 'Equals' },
  { value: '!=', label: 'Not Equals' },
  { value: '>', label: 'Greater Than' },
  { value: '<', label: 'Less Than' },
  { value: '>=', label: 'Greater or Equal' },
  { value: '<=', label: 'Less or Equal' },
  { value: 'like', label: 'Contains' },
  { value: 'ilike', label: 'Contains (case-insensitive)' },
  { value: 'in', label: 'In' },
  { value: 'not in', label: 'Not In' },
];

const AdvancedSearchDialog: React.FC<AdvancedSearchDialogProps> = ({
  open,
  onClose,
  onApply,
  fields,
  currentDomain = [],
}) => {
  const [conditions, setConditions] = useState<FilterCondition[]>(() => {
    // Parse current domain into conditions
    if (currentDomain.length === 0) {
      return [{ field: '', operator: '=', value: '' }];
    }
    
    // Convert domain to conditions (simplified - assumes simple domain format)
    const parsedConditions: FilterCondition[] = [];
    currentDomain.forEach((item: any) => {
      if (Array.isArray(item) && item.length >= 3) {
        parsedConditions.push({
          field: String(item[0] || ''),
          operator: String(item[1] || '='),
          value: String(item[2] || ''),
        });
      }
    });
    
    return parsedConditions.length > 0 ? parsedConditions : [{ field: '', operator: '=', value: '' }];
  });

  const handleAddCondition = () => {
    setConditions([...conditions, { field: '', operator: '=', value: '' }]);
  };

  const handleRemoveCondition = (index: number) => {
    if (conditions.length > 1) {
      setConditions(conditions.filter((_, i) => i !== index));
    }
  };

  const handleConditionChange = (index: number, field: keyof FilterCondition, value: string) => {
    const newConditions = [...conditions];
    newConditions[index] = { ...newConditions[index], [field]: value };
    setConditions(newConditions);
  };

  const handleClear = () => {
    setConditions([{ field: '', operator: '=', value: '' }]);
  };

  const handleApply = () => {
    // Build domain from conditions
    const domain: any[] = [];
    
    conditions.forEach(condition => {
      if (condition.field && condition.value) {
        // Convert value based on field type
        let value: any = condition.value;
        const field = fields.find(f => f.name === condition.field);
        
        if (field) {
          // Type conversion
          if (field.type === 'integer' || field.type === 'number') {
            const num = parseFloat(value);
            if (!isNaN(num)) {
              value = num;
            }
          } else if (field.type === 'boolean') {
            value = value.toLowerCase() === 'true' || value === '1';
          }
        }
        
        // Handle 'in' and 'not in' operators
        if (condition.operator === 'in' || condition.operator === 'not in') {
          // Split comma-separated values
          const values = value.split(',').map((v: string) => v.trim()).filter((v: string) => v);
          if (values.length > 0) {
            domain.push([condition.field, condition.operator, values]);
          }
        } else {
          domain.push([condition.field, condition.operator, value]);
        }
      }
    });
    
    onApply(domain);
    onClose();
  };

  return (
    <Dialog open={open} onClose={onClose} maxWidth="md" fullWidth>
      <DialogTitle>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <Typography variant="h6">Advanced Search</Typography>
          <IconButton size="small" onClick={handleClear} title="Clear all filters">
            <Clear />
          </IconButton>
        </Box>
      </DialogTitle>
      <DialogContent>
        <Box sx={{ mt: 2 }}>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
            Add filter conditions to search for records. All conditions are combined with AND.
          </Typography>

          {conditions.map((condition, index) => (
            <Box key={index} sx={{ mb: 2, p: 2, border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
              <Box sx={{ display: 'flex', gap: 2, alignItems: 'flex-start' }}>
                <FormControl sx={{ minWidth: 150 }}>
                  <InputLabel>Field</InputLabel>
                  <Select
                    value={condition.field}
                    label="Field"
                    onChange={(e) => handleConditionChange(index, 'field', e.target.value)}
                  >
                    {fields.map((field) => (
                      <MenuItem key={field.name} value={field.name}>
                        {field.label}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>

                <FormControl sx={{ minWidth: 180 }}>
                  <InputLabel>Operator</InputLabel>
                  <Select
                    value={condition.operator}
                    label="Operator"
                    onChange={(e) => handleConditionChange(index, 'operator', e.target.value)}
                  >
                    {operators.map((op) => (
                      <MenuItem key={op.value} value={op.value}>
                        {op.label}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>

                <TextField
                  fullWidth
                  label="Value"
                  value={condition.value}
                  onChange={(e) => handleConditionChange(index, 'value', e.target.value)}
                  placeholder={
                    condition.operator === 'in' || condition.operator === 'not in'
                      ? 'Comma-separated values (e.g., value1, value2)'
                      : 'Enter value'
                  }
                  helperText={
                    condition.operator === 'in' || condition.operator === 'not in'
                      ? 'Separate multiple values with commas'
                      : ''
                  }
                />

                {conditions.length > 1 && (
                  <IconButton
                    color="error"
                    onClick={() => handleRemoveCondition(index)}
                    sx={{ mt: 1 }}
                  >
                    <Delete />
                  </IconButton>
                )}
              </Box>
            </Box>
          ))}

          <Button
            startIcon={<Add />}
            onClick={handleAddCondition}
            variant="outlined"
            sx={{ mt: 1 }}
          >
            Add Condition
          </Button>

          {conditions.length > 1 && (
            <Box sx={{ mt: 2, p: 1, bgcolor: 'info.light', borderRadius: 1 }}>
              <Typography variant="body2" color="text.secondary">
                <strong>Note:</strong> All conditions are combined with AND. To use OR, you'll need to apply filters separately or use the API directly.
              </Typography>
            </Box>
          )}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cancel</Button>
        <Button
          onClick={handleApply}
          variant="contained"
          startIcon={<Search />}
        >
          Apply Filters
        </Button>
      </DialogActions>
    </Dialog>
  );
};

export default AdvancedSearchDialog;

