import React, { useState, useEffect } from 'react';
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
  Switch,
  FormControlLabel,
  Chip,
} from '@mui/material';
import { Save, Cancel } from '@mui/icons-material';
import { NULL_WHEN_EMPTY_FIELD_TYPES } from '../utils/emptyFieldValues';

interface Field {
  name: string;
  label: string;
  type: string;
  required?: boolean;
  options?: Array<{ value: any; label: string }>;
}

interface BulkUpdateDialogProps {
  open: boolean;
  onClose: () => void;
  onConfirm: (values: Record<string, any>) => Promise<void>;
  fields: Field[];
  selectedCount: number;
  model?: string; // Optional model name (for future use)
}

const BulkUpdateDialog: React.FC<BulkUpdateDialogProps> = ({
  open,
  onClose,
  onConfirm,
  fields,
  selectedCount,
}) => {
  const [updateValues, setUpdateValues] = useState<Record<string, any>>({});
  const [selectedFields, setSelectedFields] = useState<Set<string>>(new Set());
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (open) {
      setUpdateValues({});
      setSelectedFields(new Set());
      setErrors({});
    }
  }, [open]);

  const handleFieldToggle = (fieldName: string) => {
    setSelectedFields(prev => {
      const newSet = new Set(prev);
      if (newSet.has(fieldName)) {
        newSet.delete(fieldName);
        // Remove value when field is deselected
        const newValues = { ...updateValues };
        delete newValues[fieldName];
        setUpdateValues(newValues);
      } else {
        newSet.add(fieldName);
      }
      return newSet;
    });
  };

  const handleValueChange = (fieldName: string, value: any) => {
    setUpdateValues(prev => ({
      ...prev,
      [fieldName]: value,
    }));
    // Clear error for this field
    if (errors[fieldName]) {
      setErrors(prev => {
        const newErrors = { ...prev };
        delete newErrors[fieldName];
        return newErrors;
      });
    }
  };

  const validate = (): boolean => {
    const newErrors: Record<string, string> = {};
    
    selectedFields.forEach(fieldName => {
      const field = fields.find(f => f.name === fieldName);
      if (!field) return;
      
      const value = updateValues[fieldName];
      
      // Check required fields
      if (field.required && (value === undefined || value === null || value === '')) {
        newErrors[fieldName] = `${field.label} is required`;
        return;
      }
      
      // Validate email format
      if (field.type === 'email' && value && typeof value === 'string') {
        if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value)) {
          newErrors[fieldName] = 'Invalid email format';
        }
      }
    });
    
    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleConfirm = async () => {
    if (!validate()) {
      return;
    }

    if (selectedFields.size === 0) {
      setErrors({ _general: 'Please select at least one field to update' });
      return;
    }

    // Build values object with only selected fields. An empty text-like field
    // is submitted as null (not "") so the column is stored as NULL and reads
    // back as False, matching FormView.buildSubmitValues and the Odoo client.
    const typeByField = new Map(fields.map(field => [field.name, field.type]));
    const valuesToUpdate: Record<string, any> = {};
    selectedFields.forEach(fieldName => {
      const value = updateValues[fieldName];
      if (value !== undefined) {
        const fieldType = typeByField.get(fieldName) ?? '';
        valuesToUpdate[fieldName] =
          value === '' && NULL_WHEN_EMPTY_FIELD_TYPES.has(fieldType) ? null : value;
      }
    });

    if (Object.keys(valuesToUpdate).length === 0) {
      setErrors({ _general: 'Please provide values for at least one field' });
      return;
    }

    setLoading(true);
    try {
      await onConfirm(valuesToUpdate);
      onClose();
    } catch (error: any) {
      setErrors({ _general: error?.message || 'Failed to update records' });
    } finally {
      setLoading(false);
    }
  };

  const renderFieldInput = (field: Field) => {
    const value = updateValues[field.name];
    const hasError = !!errors[field.name];

    switch (field.type) {
      case 'boolean':
        return (
          <FormControlLabel
            control={
              <Switch
                checked={value || false}
                onChange={(e) => handleValueChange(field.name, e.target.checked)}
              />
            }
            label={field.label}
          />
        );

      case 'select':
        return (
          <FormControl fullWidth error={hasError}>
            <InputLabel>{field.label}</InputLabel>
            <Select
              value={value || ''}
              label={field.label}
              onChange={(e) => handleValueChange(field.name, e.target.value)}
            >
              {field.options?.map((option) => (
                <MenuItem key={option.value} value={option.value}>
                  {option.label}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
        );

      default:
        return (
          <TextField
            fullWidth
            label={field.label}
            type={field.type === 'tel' || field.type === 'url' ? 'text' : field.type}
            value={value || ''}
            onChange={(e) => handleValueChange(field.name, e.target.value)}
            error={hasError}
            helperText={errors[field.name]}
            required={field.required}
          />
        );
    }
  };

  // Filter out readonly/computed fields and system fields
  const editableFields = fields.filter(f => 
    !f.name.includes('_at') && 
    f.name !== 'id' && 
    f.name !== 'create_date' && 
    f.name !== 'write_date'
  );

  return (
    <Dialog open={open} onClose={onClose} maxWidth="md" fullWidth>
      <DialogTitle>
        Bulk Update {selectedCount} Record{selectedCount > 1 ? 's' : ''}
      </DialogTitle>
      <DialogContent>
        <Box sx={{ mt: 2 }}>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
            Select the fields you want to update for all {selectedCount} selected record{selectedCount > 1 ? 's' : ''}.
          </Typography>

          {errors._general && (
            <Box sx={{ mb: 2, p: 1, bgcolor: 'error.light', borderRadius: 1 }}>
              <Typography color="error">{errors._general}</Typography>
            </Box>
          )}

          <Box sx={{ mb: 3 }}>
            <Typography variant="subtitle2" sx={{ mb: 1 }}>
              Select Fields to Update:
            </Typography>
            <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }}>
              {editableFields.map(field => (
                <Chip
                  key={field.name}
                  label={field.label}
                  onClick={() => handleFieldToggle(field.name)}
                  color={selectedFields.has(field.name) ? 'primary' : 'default'}
                  variant={selectedFields.has(field.name) ? 'filled' : 'outlined'}
                />
              ))}
            </Box>
          </Box>

          {selectedFields.size > 0 && (
            <Box>
              <Typography variant="subtitle2" sx={{ mb: 2 }}>
                Update Values:
              </Typography>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
                {editableFields
                  .filter(field => selectedFields.has(field.name))
                  .map(field => (
                    <Box key={field.name}>
                      {renderFieldInput(field)}
                    </Box>
                  ))}
              </Box>
            </Box>
          )}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} startIcon={<Cancel />} disabled={loading}>
          Cancel
        </Button>
        <Button
          onClick={handleConfirm}
          variant="contained"
          startIcon={<Save />}
          disabled={loading || selectedFields.size === 0}
        >
          {loading ? 'Updating...' : `Update ${selectedCount} Record${selectedCount > 1 ? 's' : ''}`}
        </Button>
      </DialogActions>
    </Dialog>
  );
};

export default BulkUpdateDialog;

