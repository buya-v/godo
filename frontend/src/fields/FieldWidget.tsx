import React from 'react';
import { TextField, FormControl, FormHelperText, InputLabel, Select, MenuItem, Checkbox, FormControlLabel } from '@mui/material';
import { borderlessFieldSx } from '../theme/fieldStyles';

interface FieldWidgetProps {
  model: string;
  field: string;
  value: any;
  onChange: (value: any) => void;
  type?: string;
  required?: boolean;
  readonly?: boolean;
  error?: boolean;
  helperText?: string;
  options?: Array<{ value: any; label: string }>;
}

const FieldWidget: React.FC<FieldWidgetProps> = ({
  field,
  value,
  onChange,
  type = 'char',
  required = false,
  readonly = false,
  error = false,
  helperText,
  options = [],
}) => {
  const handleChange = (newValue: any) => {
    onChange(newValue);
  };

  switch (type) {
    case 'char':
    case 'text':
      return (
        <TextField
          label={field}
          value={value || ''}
          onChange={(e) => handleChange(e.target.value)}
          required={required}
          disabled={readonly}
          fullWidth
          multiline={type === 'text'}
          rows={type === 'text' ? 4 : 1}
          error={error}
          helperText={helperText}
          sx={borderlessFieldSx}
        />
      );

    case 'integer':
    case 'float':
      return (
        <TextField
          label={field}
          type="number"
          value={value || ''}
          onChange={(e) => handleChange(type === 'integer' ? parseInt(e.target.value) : parseFloat(e.target.value))}
          required={required}
          disabled={readonly}
          fullWidth
          error={error}
          helperText={helperText}
          sx={borderlessFieldSx}
        />
      );

    case 'boolean':
      return (
        <FormControlLabel
          control={
            <Checkbox
              checked={value || false}
              onChange={(e) => handleChange(e.target.checked)}
              disabled={readonly}
            />
          }
          label={field}
        />
      );

    case 'selection':
      return (
        <FormControl fullWidth required={required} disabled={readonly} error={error} sx={borderlessFieldSx}>
          <InputLabel>{field}</InputLabel>
          <Select
            value={value || ''}
            onChange={(e) => handleChange(e.target.value)}
            label={field}
          >
            {!required && <MenuItem value="">None</MenuItem>}
            {options.map((option) => (
              <MenuItem key={String(option.value)} value={option.value}>
                {option.label}
              </MenuItem>
            ))}
          </Select>
          {helperText && <FormHelperText>{helperText}</FormHelperText>}
        </FormControl>
      );

    default:
      return (
        <TextField
          label={field}
          value={value || ''}
          onChange={(e) => handleChange(e.target.value)}
          required={required}
          disabled={readonly}
          fullWidth
          error={error}
          helperText={helperText}
          sx={borderlessFieldSx}
        />
      );
  }
};

export default FieldWidget;
