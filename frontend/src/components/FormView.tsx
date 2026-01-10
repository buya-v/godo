import React, { useState, useEffect } from 'react';
import {
  Paper,
  Box,
  TextField,
  Button,
  Typography,
  Grid,
  FormControlLabel,
  Switch,
  MenuItem,
  Select,
  FormControl,
  InputLabel,
  CircularProgress,
  Tooltip,
  Chip,
} from '@mui/material';
import { Save, Cancel, Calculate, Edit } from '@mui/icons-material';
import { useKeyboardShortcuts } from '../hooks/useKeyboardShortcuts';
import One2manyField from './One2manyField';
import Many2manyField from './Many2manyField';
import Many2oneSelect from './Many2oneSelect';
import FavoriteButton from './FavoriteButton';

export interface Field {
  name: string;
  label: string;
  type: 'text' | 'email' | 'password' | 'number' | 'boolean' | 'select' | 'date' | 'datetime' | 'tel' | 'url' | 'many2one' | 'float' | 'textarea' | 'one2many' | 'many2many' | 'reference';
  required?: boolean;
  readonly?: boolean;
  computed?: boolean; // Indicates if field is computed
  options?: { value: string | number; label: string }[];
  defaultValue?: any;
  relation?: string; // For many2one, one2many, many2many fields
  fields?: Array<{ // For one2many fields
    name: string;
    label: string;
    type: string;
    required?: boolean;
    options?: Array<{ value: any; label: string }>;
  }>;
  displayField?: string; // For many2many fields (field to display, default: "name")
}

interface FormViewProps {
  title: string;
  fields: Field[];
  initialValues?: Record<string, any>;
  onSubmit?: (values: Record<string, any>) => Promise<void>;
  onCancel: () => void;
  loading?: boolean;
  submitLabel?: string;
  cancelLabel?: string;
  customFields?: React.ReactNode;
  serverErrors?: Record<string, string>; // Server-side validation errors (e.g., from constraints)
  readOnly?: boolean;
  onEdit?: () => void;
  // Favorites support
  model?: string; // Model name for favorites
  recordId?: number; // Record ID for favorites
}

const FormView: React.FC<FormViewProps> = ({
  title,
  fields,
  initialValues = {},
  onSubmit,
  onCancel,
  loading = false,
  submitLabel = 'Save',
  cancelLabel = 'Cancel',
  customFields,
  serverErrors = {},
  readOnly = false,
  onEdit,
  model,
  recordId,
}) => {
  const [values, setValues] = useState<Record<string, any>>({});
  const [errors, setErrors] = useState<Record<string, string>>({});

  useEffect(() => {
    const defaultValues: Record<string, any> = {};
    fields.forEach((field) => {
      defaultValues[field.name] = initialValues[field.name] ?? field.defaultValue ?? '';
    });
    setValues(defaultValues);
  }, [fields, initialValues]);

  // Update errors when serverErrors prop changes
  useEffect(() => {
    if (Object.keys(serverErrors).length > 0) {
      setErrors((prev) => ({ ...prev, ...serverErrors }));
    }
  }, [serverErrors]);

  const handleChange = (name: string, value: any) => {
    setValues((prev) => ({ ...prev, [name]: value }));
    // Clear error when user starts typing
    if (errors[name]) {
      setErrors((prev) => {
        const newErrors = { ...prev };
        delete newErrors[name];
        return newErrors;
      });
    }
  };

  // Validation patterns
  const emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
  const phoneRegex = /^[\d\s\-\+\(\)]+$/;
  const urlRegex = /^(https?:\/\/)?([\da-z.-]+)\.([a-z.]{2,6})([/\w .-]*)*\/?$/i;

  const validate = (): boolean => {
    const newErrors: Record<string, string> = {};
    fields.forEach((field) => {
      const value = values[field.name];

      // Required field validation
      if (field.required && (!value || (typeof value === 'string' && value.trim() === ''))) {
        newErrors[field.name] = `${field.label} is required`;
        return; // Continue to next field
      }

      // Skip validation if field is empty and not required
      if (!value || (typeof value === 'string' && value.trim() === '')) {
        return; // Continue to next field
      }

      // Email format validation
      if (field.type === 'email' && value && typeof value === 'string') {
        if (!emailRegex.test(value)) {
          newErrors[field.name] = 'Please enter a valid email address';
        }
      }

      // URL format validation
      if (field.type === 'url' && value && typeof value === 'string') {
        if (!urlRegex.test(value)) {
          newErrors[field.name] = 'Please enter a valid URL';
        }
      }

      // Number validation
      if ((field.type === 'number' || field.type === 'float') && value !== '' && value !== null) {
        const numValue = typeof value === 'string' ? parseFloat(value) : value;
        if (isNaN(numValue)) {
          newErrors[field.name] = 'Please enter a valid number';
        }
      }

      // Phone format validation (for fields of type tel or named 'phone')
      if ((field.type === 'tel' || field.name === 'phone') && value && typeof value === 'string') {
        const cleanedPhone = value.replace(/[\s\-\(\)]/g, '');
        if (cleanedPhone.length > 0 && !phoneRegex.test(value)) {
          newErrors[field.name] = 'Please enter a valid phone number';
        }
        // Enforce minimum length for phone numbers
        if (cleanedPhone.length > 0 && cleanedPhone.length < 7) {
          newErrors[field.name] = 'Phone number must be at least 7 digits';
        }
      }
    });
    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = async (e?: React.FormEvent) => {
    if (e) {
      e.preventDefault();
    }
    if (readOnly || !onSubmit) {
      return;
    }
    // Clear previous server errors
    setErrors({});
    if (!validate()) {
      return;
    }
    try {
      await onSubmit(values);
    } catch (error: any) {
      // Handle constraint validation errors from backend
      if (error.response?.data?.error) {
        const errorMsg = error.response.data.error;
        // Try to extract field-specific errors
        // Format: "constraint validation failed: field_name: error message"
        const constraintMatch = errorMsg.match(/(\w+):\s*(.+)/);
        if (constraintMatch) {
          const [, fieldName, errorText] = constraintMatch;
          setErrors({ [fieldName]: errorText });
        } else {
          // General error - could be shown in a snackbar or alert
          console.error('Validation error:', errorMsg);
        }
      }
      throw error; // Re-throw to let parent handle it
    }
  };

  // Keyboard shortcuts for form
  useKeyboardShortcuts([
    {
      key: 's',
      ctrl: true,
      action: () => {
        if (!loading) {
          handleSubmit();
        }
      },
      description: 'Save form',
    },
    {
      key: 'Escape',
      action: () => {
        if (onCancel) {
          onCancel();
        }
      },
      description: 'Cancel',
    },
  ]);

  const renderField = (field: Field) => {
    const hasError = !!errors[field.name];
    const errorText = errors[field.name];
    const isComputed = field.computed || false;
    const isReadonly = readOnly || field.readonly || isComputed; // Form readOnly or computed fields are always readonly

    // Field label with computed indicator and required indicator
    const fieldLabel = (
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
        {field.label}
        {field.required && (
          <Typography component="span" color="error" sx={{ ml: 0.5 }}>
            *
          </Typography>
        )}
        {isComputed && (
          <Tooltip title="This field is computed automatically">
            <Chip
              icon={<Calculate />}
              label="Computed"
              size="small"
              variant="outlined"
              sx={{ height: 20, fontSize: '0.7rem' }}
            />
          </Tooltip>
        )}
      </Box>
    );

    switch (field.type) {
      case 'boolean':
        return (
          <FormControlLabel
            control={
              <Switch
                checked={values[field.name] || false}
                onChange={(e) => handleChange(field.name, e.target.checked)}
                disabled={isReadonly || loading}
              />
            }
            label={fieldLabel}
          />
        );

      case 'select':
        return (
          <FormControl fullWidth error={hasError} disabled={isReadonly || loading}>
            <InputLabel>{field.label}</InputLabel>
            <Select
              value={values[field.name] || ''}
              label={field.label}
              onChange={(e) => handleChange(field.name, e.target.value)}
            >
              {!field.required && <MenuItem value="">None</MenuItem>}
              {field.options?.map((option) => (
                <MenuItem key={String(option.value)} value={option.value}>
                  {option.label}
                </MenuItem>
              ))}
            </Select>
            {hasError && <Typography variant="caption" color="error" sx={{ mt: 0.5, ml: 1.75 }}>
              {errorText}
            </Typography>}
          </FormControl>
        );

      case 'many2one':
        // If relation is specified, use the enhanced Many2oneSelect with quick create
        if (field.relation) {
          return (
            <Many2oneSelect
              label={fieldLabel}
              value={values[field.name] || null}
              onChange={(value) => handleChange(field.name, value)}
              model={field.relation}
              required={field.required}
              disabled={isReadonly || loading}
              error={hasError}
              helperText={errorText}
              displayField={field.displayField || 'name'}
              enableQuickCreate={!isReadonly}
              enableOpenRecord={true}
            />
          );
        }
        // Fallback to simple select if no relation specified (legacy behavior)
        return (
          <FormControl fullWidth error={hasError} disabled={isReadonly || loading}>
            <InputLabel>{field.label}</InputLabel>
            <Select
              value={values[field.name] || ''}
              label={field.label}
              onChange={(e) => handleChange(field.name, e.target.value)}
            >
              {!field.required && <MenuItem value="">None</MenuItem>}
              {field.options?.map((option) => (
                <MenuItem key={String(option.value)} value={option.value}>
                  {option.label}
                </MenuItem>
              ))}
            </Select>
            {hasError && <Typography variant="caption" color="error" sx={{ mt: 0.5, ml: 1.75 }}>
              {errorText}
            </Typography>}
          </FormControl>
        );

      case 'float':
        return (
          <TextField
            fullWidth
            label={fieldLabel}
            name={field.name}
            type="number"
            inputProps={{ step: '0.01' }}
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value ? parseFloat(e.target.value) : null)}
            required={field.required}
            disabled={isReadonly || loading}
            error={hasError}
            helperText={errorText}
          />
        );

      case 'textarea':
        return (
          <TextField
            fullWidth
            label={fieldLabel}
            name={field.name}
            multiline
            rows={4}
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value)}
            required={field.required}
            disabled={isReadonly || loading}
            error={hasError}
            helperText={errorText}
          />
        );

      case 'one2many':
        return (
          <One2manyField
            label={fieldLabel}
            value={values[field.name]}
            onChange={(value) => handleChange(field.name, value)}
            relation={field.relation || ''}
            fields={field.fields || []}
            readonly={isReadonly}
            required={field.required}
          />
        );

      case 'many2many':
        return (
          <Many2manyField
            label={fieldLabel}
            value={values[field.name]}
            onChange={(value) => handleChange(field.name, value)}
            relation={field.relation || ''}
            readonly={isReadonly}
            required={field.required}
            displayField={field.displayField}
          />
        );

      default:
        return (
          <TextField
            fullWidth
            label={fieldLabel}
            name={field.name}
            type={field.type === 'tel' || field.type === 'url' ? 'text' : field.type}
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value)}
            required={field.required}
            disabled={isReadonly || loading}
            error={hasError}
            helperText={
              errorText || (isComputed ? 'This field is computed automatically' : '')
            }
            onBlur={() => {
              // Validate on blur for better UX
              const value = values[field.name];
              if (field.required && (!value || (typeof value === 'string' && value.trim() === ''))) {
                if (!errors[field.name]) {
                  setErrors({ ...errors, [field.name]: `${field.label} is required` });
                }
              }
            }}
            InputProps={{
              endAdornment: isComputed ? (
                <Tooltip title="Computed field">
                  <Calculate sx={{ color: 'text.secondary', ml: 1 }} />
                </Tooltip>
              ) : undefined,
            }}
          />
        );
    }
  };

  return (
    <Paper sx={{ p: 3 }}>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 2 }}>
        <Typography variant="h5">
          {title}
        </Typography>
        {model && recordId && (
          <FavoriteButton
            model={model}
            recordId={recordId}
            size="medium"
          />
        )}
      </Box>
      <form onSubmit={handleSubmit}>
        <Grid container spacing={2} sx={{ mt: 1 }}>
          {fields.map((field) => (
            <Grid item xs={12} sm={6} key={field.name}>
              {renderField(field)}
            </Grid>
          ))}
          {customFields && (
            <Grid item xs={12}>
              {customFields}
            </Grid>
          )}
        </Grid>
        <Box sx={{ display: 'flex', gap: 2, mt: 3, justifyContent: 'flex-end' }}>
          <Button
            variant="outlined"
            startIcon={<Cancel />}
            onClick={onCancel}
            disabled={loading}
          >
            {readOnly ? 'Back' : cancelLabel}
          </Button>
          {readOnly ? (
            onEdit && (
              <Button
                variant="contained"
                startIcon={<Edit />}
                onClick={onEdit}
              >
                Edit
              </Button>
            )
          ) : (
            <Button
              type="submit"
              variant="contained"
              startIcon={loading ? <CircularProgress size={20} /> : <Save />}
              disabled={loading}
            >
              {submitLabel}
            </Button>
          )}
        </Box>
      </form>
    </Paper>
  );
};

export default FormView;

