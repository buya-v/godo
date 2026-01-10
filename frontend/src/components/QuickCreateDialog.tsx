import React, { useState, useEffect } from 'react';
import {
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Button,
  TextField,
  Box,
  CircularProgress,
  Alert,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  FormControlLabel,
  Switch,
} from '@mui/material';
import { Add } from '@mui/icons-material';
import apiClient from '../services/api';

export interface QuickCreateField {
  name: string;
  label: string;
  type: 'char' | 'text' | 'integer' | 'float' | 'boolean' | 'selection' | 'email' | 'date';
  required?: boolean;
  options?: Array<{ value: any; label: string }>;
  defaultValue?: any;
}

export interface QuickCreateDialogProps {
  open: boolean;
  onClose: () => void;
  onCreated: (id: number, displayName: string) => void;
  model: string;
  title?: string;
  fields?: QuickCreateField[];
  // If fields not provided, we'll fetch model definition and use common fields
}

// Default fields for common models
const DEFAULT_FIELDS: Record<string, QuickCreateField[]> = {
  'res.partner': [
    { name: 'name', label: 'Name', type: 'char', required: true },
    { name: 'email', label: 'Email', type: 'email' },
    { name: 'phone', label: 'Phone', type: 'char' },
    { name: 'is_company', label: 'Is Company', type: 'boolean', defaultValue: false },
  ],
  'res.company': [
    { name: 'name', label: 'Name', type: 'char', required: true },
  ],
  'res.users': [
    { name: 'name', label: 'Name', type: 'char', required: true },
    { name: 'login', label: 'Login', type: 'char', required: true },
    { name: 'email', label: 'Email', type: 'email' },
  ],
  'product.product': [
    { name: 'name', label: 'Name', type: 'char', required: true },
    { name: 'list_price', label: 'Price', type: 'float', defaultValue: 0 },
    { name: 'type', label: 'Type', type: 'selection', options: [
      { value: 'consu', label: 'Consumable' },
      { value: 'service', label: 'Service' },
      { value: 'product', label: 'Storable' },
    ], defaultValue: 'consu' },
  ],
  'res.groups': [
    { name: 'name', label: 'Name', type: 'char', required: true },
  ],
};

// Fallback fields if model not in defaults
const FALLBACK_FIELDS: QuickCreateField[] = [
  { name: 'name', label: 'Name', type: 'char', required: true },
];

const QuickCreateDialog: React.FC<QuickCreateDialogProps> = ({
  open,
  onClose,
  onCreated,
  model,
  title,
  fields: providedFields,
}) => {
  const [values, setValues] = useState<Record<string, any>>({});
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Determine which fields to use
  const fields = providedFields || DEFAULT_FIELDS[model] || FALLBACK_FIELDS;

  // Initialize values with defaults when dialog opens
  useEffect(() => {
    if (open) {
      const initialValues: Record<string, any> = {};
      fields.forEach(field => {
        if (field.defaultValue !== undefined) {
          initialValues[field.name] = field.defaultValue;
        }
      });
      setValues(initialValues);
      setError(null);
    }
  }, [open, fields]);

  const handleChange = (fieldName: string, value: any) => {
    setValues(prev => ({ ...prev, [fieldName]: value }));
  };

  const handleSubmit = async () => {
    // Validate required fields
    for (const field of fields) {
      if (field.required && !values[field.name]) {
        setError(`${field.label} is required`);
        return;
      }
    }

    setLoading(true);
    setError(null);

    try {
      const response = await apiClient.create(model, values);
      // Get the display name (usually 'name' field)
      const displayName = values.name || `${model} #${response.id}`;
      onCreated(response.id, displayName);
      onClose();
    } catch (err: any) {
      setError(err.message || 'Failed to create record');
    } finally {
      setLoading(false);
    }
  };

  const renderField = (field: QuickCreateField) => {
    switch (field.type) {
      case 'boolean':
        return (
          <FormControlLabel
            key={field.name}
            control={
              <Switch
                checked={values[field.name] || false}
                onChange={(e) => handleChange(field.name, e.target.checked)}
                disabled={loading}
              />
            }
            label={field.label}
          />
        );

      case 'selection':
        return (
          <FormControl key={field.name} fullWidth size="small" required={field.required}>
            <InputLabel>{field.label}</InputLabel>
            <Select
              value={values[field.name] || ''}
              label={field.label}
              onChange={(e) => handleChange(field.name, e.target.value)}
              disabled={loading}
            >
              {!field.required && <MenuItem value="">None</MenuItem>}
              {field.options?.map((option) => (
                <MenuItem key={String(option.value)} value={option.value}>
                  {option.label}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
        );

      case 'integer':
      case 'float':
        return (
          <TextField
            key={field.name}
            label={field.label}
            type="number"
            value={values[field.name] ?? ''}
            onChange={(e) => {
              const val = e.target.value;
              handleChange(field.name, field.type === 'integer' ? parseInt(val) || 0 : parseFloat(val) || 0);
            }}
            required={field.required}
            disabled={loading}
            fullWidth
            size="small"
            inputProps={field.type === 'float' ? { step: 0.01 } : {}}
          />
        );

      case 'text':
        return (
          <TextField
            key={field.name}
            label={field.label}
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value)}
            required={field.required}
            disabled={loading}
            fullWidth
            size="small"
            multiline
            rows={3}
          />
        );

      case 'date':
        return (
          <TextField
            key={field.name}
            label={field.label}
            type="date"
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value)}
            required={field.required}
            disabled={loading}
            fullWidth
            size="small"
            InputLabelProps={{ shrink: true }}
          />
        );

      case 'email':
        return (
          <TextField
            key={field.name}
            label={field.label}
            type="email"
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value)}
            required={field.required}
            disabled={loading}
            fullWidth
            size="small"
          />
        );

      case 'char':
      default:
        return (
          <TextField
            key={field.name}
            label={field.label}
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value)}
            required={field.required}
            disabled={loading}
            fullWidth
            size="small"
          />
        );
    }
  };

  // Format model name for display
  const formatModelName = (modelName: string): string => {
    return modelName
      .split('.')
      .pop()!
      .split('_')
      .map(word => word.charAt(0).toUpperCase() + word.slice(1))
      .join(' ');
  };

  return (
    <Dialog open={open} onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
          <Add />
          {title || `Create ${formatModelName(model)}`}
        </Box>
      </DialogTitle>
      <DialogContent>
        {error && (
          <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
            {error}
          </Alert>
        )}
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, mt: 1 }}>
          {fields.map(renderField)}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={loading}>
          Cancel
        </Button>
        <Button
          variant="contained"
          onClick={handleSubmit}
          disabled={loading}
          startIcon={loading ? <CircularProgress size={16} /> : <Add />}
        >
          Create
        </Button>
      </DialogActions>
    </Dialog>
  );
};

export default QuickCreateDialog;
