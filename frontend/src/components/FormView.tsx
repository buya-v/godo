import React, { useState, useEffect, useRef } from 'react';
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
  Tabs,
  Tab,
  Divider,
  Chip,
} from '@mui/material';
import { Save, Cancel, Calculate, Edit } from '@mui/icons-material';
import { useKeyboardShortcuts } from '../hooks/useKeyboardShortcuts';
import One2manyField from './One2manyField';
import Many2manyField from './Many2manyField';
import Many2oneSelect from './Many2oneSelect';
import FavoriteButton from './FavoriteButton';
import apiClient from '../services/api';
import { FormLayout, FormGroup as FormGroupType, FormNotebook, ViewField } from '../services/api';
import { NULL_WHEN_EMPTY_FIELD_TYPES } from '../utils/emptyFieldValues';
import { evalModifierResult } from '../utils/evalModifier';

export interface Field {
  name: string;
  label: string;
  type: 'text' | 'email' | 'password' | 'number' | 'boolean' | 'select' | 'date' | 'datetime' | 'tel' | 'url' | 'many2one' | 'float' | 'textarea' | 'one2many' | 'many2many' | 'reference' | 'unknown';
  required?: boolean;
  readonly?: boolean;
  computed?: boolean; // Indicates if field is computed
  invisible?: string; // raw arch modifier expression; hidden when it evaluates true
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
  // Transient onchange dispatch. Kept separate from the favorites props above
  // so wiring onchange does not also change the header's star button.
  onchangeModel?: string; // Model name sent with the onchange RPC
  onchangeRecordId?: number; // Record ID sent with the onchange RPC
  // Structured layout support (for Odoo-style grouped/tabbed forms)
  layout?: FormLayout;
}

const EMPTY_INITIAL_VALUES: Record<string, any> = {};

// Field types backed by non-text database columns. An empty string cannot be
// coerced to these column types, so we omit them on submit and let the
// database apply its default (NULL/0/etc.).
const OMIT_EMPTY_FIELD_TYPES = new Set([
  'number',
  'float',
  'boolean',
  'select',
  'date',
  'datetime',
  'many2one',
  'one2many',
  'many2many',
  'reference',
]);

const buildSubmitValues = (
  values: Record<string, any>,
  fields: Field[],
): Record<string, any> => {
  const typeByField = new Map<string, string>();
  fields.forEach((field) => typeByField.set(field.name, field.type));

  const result: Record<string, any> = {};
  for (const [name, value] of Object.entries(values)) {
    const fieldType = typeByField.get(name) ?? '';
    // Fields with an unresolved backend type cannot be serialized correctly,
    // so they are never submitted (the backend omits `type` for fields absent
    // from both ir_model_fields and the registry, e.g. sale.order's flattened
    // `order_lines`, `company_id`, `validity_date`).
    if (fieldType === 'unknown') {
      continue;
    }
    if (value === '' && OMIT_EMPTY_FIELD_TYPES.has(fieldType)) {
      continue;
    }
    if (value === '' && NULL_WHEN_EMPTY_FIELD_TYPES.has(fieldType)) {
      result[name] = null;
      continue;
    }
    result[name] = value;
  }
  return result;
};

const FormView: React.FC<FormViewProps> = ({
  title,
  fields,
  initialValues = EMPTY_INITIAL_VALUES,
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
  onchangeModel,
  onchangeRecordId,
  layout,
}) => {
  const [values, setValues] = useState<Record<string, any>>({});
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [activeTab, setActiveTab] = useState(0);

  // Mirror of `values` readable from event handlers without a re-render, so a
  // text input's commit (blur) sees the value the user just typed.
  const valuesRef = useRef<Record<string, any>>({});
  // Monotonic request id. Only the newest onchange answer is applied, so a slow
  // earlier response cannot overwrite a later one.
  const onchangeRequestRef = useRef(0);
  // Last value committed for a free-text field, so tabbing through a form
  // without editing does not re-dispatch an unchanged value.
  const committedTextValuesRef = useRef<Record<string, any>>({});

  useEffect(() => {
    const defaultValues: Record<string, any> = {};
    fields.forEach((field) => {
      defaultValues[field.name] = initialValues[field.name] ?? field.defaultValue ?? '';
    });
    valuesRef.current = defaultValues;
    setValues(defaultValues);
  }, [fields, initialValues]);

  // Update errors when serverErrors prop changes
  useEffect(() => {
    if (Object.keys(serverErrors).length > 0) {
      setErrors((prev) => ({ ...prev, ...serverErrors }));
    }
  }, [serverErrors]);

  // The server trims its onchange answer to fields_spec, so send every field
  // the form knows about. Building the spec from the full `fields` list (not
  // just the visible layout) keeps fields the server marks changed in the
  // answer even when they are not currently rendered.
  const buildOnchangeFieldsSpec = (): Record<string, Record<string, never>> => {
    const spec: Record<string, Record<string, never>> = {};
    fields.forEach((field) => {
      spec[field.name] = {};
    });
    return spec;
  };

  // Odoo's form client asks the server what else should change whenever an
  // editable field moves; the model hook decides whether the edited field has
  // dependants and returns only the values that actually moved. Dispatching on
  // every change keeps that dependency graph on the server rather than
  // duplicating it in the browser.
  const dispatchOnchange = async (changedField: string, nextValues: Record<string, any>) => {
    if (!onchangeModel || readOnly) {
      return;
    }
    const requestId = ++onchangeRequestRef.current;
    try {
      const result = await apiClient.onchange(
        onchangeModel,
        onchangeRecordId !== undefined ? [onchangeRecordId] : [],
        nextValues,
        [changedField],
        buildOnchangeFieldsSpec(),
      );
      // Drop a superseded answer: a newer request is already in flight, so
      // applying this server view would overwrite the newer one.
      if (requestId !== onchangeRequestRef.current) {
        return;
      }
      if (result?.value && Object.keys(result.value).length > 0) {
        setValues((prev) => {
          const merged = { ...prev, ...result.value };
          valuesRef.current = merged;
          return merged;
        });
      }
    } catch (error) {
      if (requestId === onchangeRequestRef.current) {
        // A failed onchange must not block the form; the typed values remain.
        console.error('onchange dispatch failed:', error);
      }
    }
  };

  // `dispatchNow` is false for free-text inputs: Odoo asks the server when the
  // input commits (change/blur), not on every keystroke. Selects, checkboxes,
  // many2one picks and x2many edits commit atomically and dispatch at once.
  const handleChange = (name: string, value: any, dispatchNow = true) => {
    const nextValues = { ...valuesRef.current, [name]: value };
    valuesRef.current = nextValues;
    setValues(nextValues);
    // Clear error when user starts typing
    if (errors[name]) {
      setErrors((prev) => {
        const newErrors = { ...prev };
        delete newErrors[name];
        return newErrors;
      });
    }
    if (dispatchNow) {
      void dispatchOnchange(name, nextValues);
    }
  };

  const handleTextCommit = (name: string) => {
    const value = valuesRef.current[name];
    if (committedTextValuesRef.current[name] === value) {
      return;
    }
    committedTextValuesRef.current[name] = value;
    void dispatchOnchange(name, valuesRef.current);
  };

  // Validation patterns
  const emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
  const phoneRegex = /^[\d\s+()-]+$/;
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
        const cleanedPhone = value.replace(/[\s()-]/g, '');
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
      await onSubmit(buildSubmitValues(values, fields));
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
      </Box>
    );

    switch (field.type) {
      case 'unknown':
        // Backend did not resolve a type for this field (not in ir_model_fields
        // nor the registry); skip rendering rather than showing a misleading
        // empty text input.
        return null;

      case 'boolean':
        return (
          <FormControlLabel
            control={
              <Switch
                checked={values[field.name] || false}
                onChange={(e) => handleChange(field.name, e.target.checked, true)}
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
            inputProps={{ step: '0.01', 'aria-label': field.label }}
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value ? parseFloat(e.target.value) : null, false)}
            onBlur={() => handleTextCommit(field.name)}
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
            inputProps={{ 'aria-label': field.label }}
            multiline
            rows={4}
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value, false)}
            onBlur={() => handleTextCommit(field.name)}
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
            inputProps={{ 'aria-label': field.label }}
            type={field.type === 'tel' || field.type === 'url' ? 'text' : field.type}
            value={values[field.name] || ''}
            onChange={(e) => handleChange(field.name, e.target.value, false)}
            required={field.required}
            disabled={isReadonly || loading}
            error={hasError}
            helperText={
              errorText || (isComputed ? 'Computed' : '')
            }
            onBlur={() => {
              // Commit the text input before validating: the server onchange
              // fires on commit, not on every keystroke.
              handleTextCommit(field.name);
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

  // Convert ViewField from API to Field type used by renderField
  function viewFieldToField(vf: ViewField): Field {
    // Map backend field types to form field types
    let fieldType: Field['type'] = 'text';

    // Widget takes precedence for special displays
    if (vf.widget === 'many2many_tags') fieldType = 'many2many';
    else if (vf.widget === 'statusbar') fieldType = 'select';
    else if (vf.widget === 'priority') fieldType = 'select';
    else {
      switch (vf.type?.toLowerCase()) {
        case 'char':
        case 'varchar':
          fieldType = 'text';
          break;
        case 'text':
          fieldType = 'textarea';
          break;
        case 'integer':
        case 'int':
          fieldType = 'number';
          break;
        case 'float':
        case 'decimal':
        case 'numeric':
          fieldType = 'float';
          break;
        case 'boolean':
        case 'bool':
          fieldType = 'boolean';
          break;
        case 'date':
          fieldType = 'date';
          break;
        case 'datetime':
        case 'timestamp':
          fieldType = 'datetime';
          break;
        case 'many2one':
          fieldType = 'many2one';
          break;
        case 'one2many':
          fieldType = 'one2many';
          break;
        case 'many2many':
          fieldType = 'many2many';
          break;
        case 'selection':
          fieldType = 'select';
          break;
        default:
          fieldType = 'unknown';
      }
    }

    return {
      name: vf.name,
      label: vf.label || vf.name.replace(/_/g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase()),
      type: fieldType,
      required: vf.required,
      readonly: vf.readonly,
      invisible: vf.invisible,
      relation: vf.relation,
      fields: vf.fields?.map(viewFieldToField),
    };
  }

  // A field whose arch invisible expression currently evaluates true is not
  // rendered. Re-evaluated on every render, so it tracks the values as they
  // change.
  const isHidden = (invisible?: string): { hidden: boolean; parsed: boolean } =>
    evalModifierResult(invisible, values);

  // Render a field, or: nothing when its modifier hides it, or a visible
  // marker when the modifier could not be parsed (fail closed, but loudly).
  // The marker names the field by its LABEL, the same string the form would
  // have put above the input, so it reads in the form's own language rather
  // than the arch's. The technical name stays in the data-testid, which is a
  // stable hook for tests and not shown to anyone. The failed expression is
  // kept verbatim: whoever can fix the arch needs to see it, and there is no
  // console to read it from in a screenshot of a bug report.
  const renderModifiedField = (field: Field, invisible?: string): React.ReactNode => {
    const { hidden, parsed } = isHidden(invisible);
    if (!parsed) {
      return (
        <Chip
          color="error"
          variant="outlined"
          size="small"
          data-testid={`modifier-error-${field.name}`}
          label={`Field "${field.label || field.name}" hidden: cannot parse invisible="${invisible}"`}
          sx={{ maxWidth: '100%' }}
        />
      );
    }
    return hidden ? null : renderField(field);
  };

  // Render a group of fields with optional header
  const renderGroup = (group: FormGroupType, index: number) => {
    const cols = group.cols || 2;
    const smSize = cols === 1 ? 12 : 6;

    return (
      <Box key={`group-${index}`} sx={{ mb: 3 }}>
        {group.label && (
          <>
            <Typography variant="subtitle1" sx={{ fontWeight: 600, color: 'text.secondary', mb: 1 }}>
              {group.label}
            </Typography>
            <Divider sx={{ mb: 2 }} />
          </>
        )}
        <Grid container spacing={2}>
          {group.fields.map((vf) => {
            const field = viewFieldToField(vf);
            const node = renderModifiedField(field, vf.invisible);
            if (node === null) return null;
            return (
              <Grid item xs={12} sm={smSize} key={field.name}>
                {node}
              </Grid>
            );
          })}
        </Grid>
      </Box>
    );
  };

  // Render notebook tabs
  const renderNotebook = (notebook: FormNotebook) => {
    return (
      <Box sx={{ mt: 3 }}>
        <Tabs
          value={activeTab}
          onChange={(_, newValue) => setActiveTab(newValue)}
          sx={{ borderBottom: 1, borderColor: 'divider' }}
        >
          {notebook.pages.map((page, idx) => (
            <Tab key={idx} label={page.label} id={`tab-${idx}`} />
          ))}
        </Tabs>
        {notebook.pages.map((page, idx) => (
          <Box
            key={idx}
            role="tabpanel"
            hidden={activeTab !== idx}
            sx={{ pt: 2 }}
          >
            {activeTab === idx && (
              <>
                {/* Render page groups */}
                {page.groups?.map((group, gIdx) => renderGroup(group, gIdx))}
                {/* Render page direct fields */}
                {page.fields && page.fields.length > 0 && (
                  <Grid container spacing={2}>
                    {page.fields.map((vf) => {
                      const field = viewFieldToField(vf);
                      const node = renderModifiedField(field, vf.invisible);
                      if (node === null) return null;
                      return (
                        <Grid item xs={12} sm={6} key={field.name}>
                          {node}
                        </Grid>
                      );
                    })}
                  </Grid>
                )}
              </>
            )}
          </Box>
        ))}
      </Box>
    );
  };

  // Render structured layout (groups + notebook)
  const renderLayout = () => {
    if (!layout) return null;

    return (
      <>
        {/* Sheet groups */}
        {layout.sheet?.map((group, idx) => renderGroup(group, idx))}

        {/* Notebook (tabs) */}
        {layout.notebook && renderNotebook(layout.notebook)}
      </>
    );
  };

  // Render flat field list (fallback when no layout)
  const renderFlatFields = () => {
    return (
      <Grid container spacing={2} sx={{ mt: 1 }}>
        {fields.map((field) => {
          const node = renderModifiedField(field, field.invisible);
          if (node === null) return null;
          return (
            <Grid item xs={12} sm={6} key={field.name}>
              {node}
            </Grid>
          );
        })}
        {customFields && (
          <Grid item xs={12}>
            {customFields}
          </Grid>
        )}
      </Grid>
    );
  };

  return (
    <Paper sx={{ p: 3 }}>
      <form onSubmit={handleSubmit} role="form" aria-label={title} noValidate>
        <Box
          className="sticky-header"
          sx={{
            position: 'sticky',
            top: 0,
            zIndex: 1100,
            mx: -3,
            mt: -3,
            mb: 3,
            px: 3,
            py: 2,
            bgcolor: 'background.paper',
            borderBottom: 1,
            borderColor: 'divider',
            boxShadow: 1,
          }}
        >
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
            <Typography variant="h5" className="sticky-header" sx={{ mr: 'auto' }}>
              {title}
            </Typography>
            {model && recordId && (
              <FavoriteButton
                model={model}
                recordId={recordId}
                size="medium"
              />
            )}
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

          {/* Status/pipeline fields belong to the sticky action header. */}
          {layout?.header && layout.header.length > 0 && (
            <Grid container spacing={2} sx={{ mt: 0 }}>
              {layout.header.map((vf) => {
                const field = viewFieldToField(vf);
                const node = renderModifiedField(field, vf.invisible);
                if (node === null) return null;
                return (
                  <Grid item xs={12} key={field.name}>
                    {node}
                  </Grid>
                );
              })}
            </Grid>
          )}
        </Box>

        {/* Use structured layout if available, otherwise render flat fields */}
        {layout && (layout.sheet || layout.notebook) ? renderLayout() : renderFlatFields()}
      </form>
    </Paper>
  );
};

export default FormView;
