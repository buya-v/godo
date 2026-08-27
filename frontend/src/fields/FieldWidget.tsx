import React from 'react';
import { TextField, FormControl, InputLabel, Select, MenuItem, Checkbox, FormControlLabel } from '@mui/material';
import { styled } from '@mui/material/styles';

const CustomTextField = styled(TextField)({
  '& .MuiInputBase-root': {
    border: 'none',
    borderRadius: 4,
    backgroundColor: '#f5f5f5',
    transition: 'border-color 0.3s, box-shadow 0.3s',
    '&:hover': {
      borderColor: '#ccc',
    },
    '&.Mui-focused': {
      borderColor: '#007bff',
      boxShadow: '0 0 0 2px #007bff',
    },
  },
  '& .MuiInputBase-input': {
    padding: '8px 12px',
  },
});

const CustomSelect = styled(Select)({
  '& .MuiSelect-select': {
    border: 'none',
    borderRadius: 4,
    backgroundColor: '#f5f5f5',
    transition: 'border-color 0.3s, box-shadow 0.3s',
    '&:hover': {
      borderColor: '#ccc',
    },
    '&.Mui-focused': {
      borderColor: '#007bff',
      boxShadow: '0 0 0 2px #007bff',
    },
  },
});

const CustomFormControl = styled(FormControl)({
  '& .MuiInputLabel-root': {
    color: '#555',
  },
});

interface FieldWidgetProps {
  model: string;
  field: string;
  value: any;
  onChange: (value: any) => void;
  type?: string;
  required?: boolean;
  readonly?: boolean;
  options?: Array<{ value: any; label: string }>;
}

const FieldWidget: React.FC<FieldWidgetProps> = ({
  field,
  value,
  onChange,
  type = 'char',
  required = false,
  readonly = false,
  options = [],
}) => {
  const handleChange = (newValue: any) => {
    onChange(newValue);
  };

  switch (type) {
    case 'char':
    case 'text':
      return (
        <CustomTextField
          label={field}
          value={value || ''}
          onChange={(e) => handleChange(e.target.value)}
          required={required}
          disabled={readonly}
          fullWidth
          multiline={type === 'text'}
          rows={type === 'text' ? 4 : 1}
        />
      );

    case 'integer':
    case 'float':
      return (
        <CustomTextField
          label={field}
          type="number"
          value={value || ''}
          onChange={(e) => handleChange(type === 'integer' ? parseInt(e.target.value) : parseFloat(e.target.value))}
          required={required}
          disabled={readonly}
          fullWidth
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
        <CustomFormControl fullWidth required={required} disabled={readonly}>
          <InputLabel>{field}</InputLabel>
          <CustomSelect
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
          </CustomSelect>
        </CustomFormControl>
      );

    default:
      return (
        <CustomTextField
          label={field}
          value={value || ''}
          onChange={(e) => handleChange(e.target.value)}
          required={required}
          disabled={readonly}
          fullWidth
        />
      );
  }
};

export default FieldWidget;
