import React, { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { Box, CircularProgress, Paper, Typography, Alert } from '@mui/material';
import apiClient, { FormLayout } from '../services/api';
import FormView from '../components/FormView';
import AttachmentPanel from '../components/AttachmentPanel';
import Chatter from '../components/Chatter';
import WorkflowButtons from '../components/WorkflowButtons';

// Models that carry the mail.thread mixin get the chatter on saved records.
const MAIL_THREAD_MODELS = ['res.partner', 'crm.lead', 'sale.order', 'project.task'];

interface ModelFormProps {
  modelPath: string;
  id?: string;
  readOnly?: boolean;
}

const ModelForm: React.FC<ModelFormProps> = ({ modelPath: modelPathProp, id: idProp, readOnly = false }) => {
  const navigate = useNavigate();
  const modelPath = modelPathProp || '';
  const id = idProp;

  // Convert path back to model name (e.g., "ir/ui/menu" -> "ir.ui.menu")
  const model = modelPath.replace(/\//g, '.');
  const recordId = id ? parseInt(id, 10) : undefined;
  const isNew = !recordId;
  
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [fields, setFields] = useState<Array<{ name: string; label: string; type: string; required?: boolean; relation?: string }>>([]);
  const [initialValues, setInitialValues] = useState<Record<string, any>>({});
  const [modelDisplayName, setModelDisplayName] = useState<string>('');
  const [formLayout, setFormLayout] = useState<FormLayout | undefined>(undefined);

  // Load model display name
  useEffect(() => {
    const loadModelInfo = async () => {
      if (!model) return;
      try {
        const info = await apiClient.getModelInfo(model);
        setModelDisplayName(info.name);
      } catch (err) {
        // Fall back to formatted model name
        setModelDisplayName(model.replace(/\./g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase()));
      }
    };
    loadModelInfo();
  }, [model]);

  useEffect(() => {
    if (model) {
      if (isNew) {
        loadModelFields();
      } else {
        loadRecord();
      }
    }
  }, [model, recordId]);

  const loadModelFields = async () => {
    if (!model) return;

    try {
      setLoading(true);
      setError(null);
      // Server defaults for the new record, applied once the fields are known.
      let loadedDefaults: Record<string, unknown> = {};

      // Fetch view definition from backend
      const viewDef = await apiClient.getViewDefinition(model, 'form');

      if (viewDef && viewDef.fields && viewDef.fields.length > 0) {
        // Convert view fields to form fields format
        const formFields = viewDef.fields.map(field => ({
          name: field.name,
          label: field.label || field.name.replace(/_/g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase()),
          type: mapFieldType(field.type, field.widget),
          required: field.required || false,
          readonly: field.readonly || false,
          relation: getRelationFromType(field.type, field.name),
        }));
        setFields(formFields);
        // Start the new record from the server's defaults, as the reference's
        // form does (e.g. account.move opens with state 'draft'); a value the
        // page already set is kept. A failed lookup leaves the form empty.
        try {
          const defaults = await apiClient.defaultGet(model, formFields.map((f) => f.name));
          loadedDefaults = defaults;
        } catch (defaultsError) {
          console.warn('default_get failed for', model, defaultsError);
        }

        // Extract layout for structured form rendering
        if (viewDef.layout) {
          setFormLayout(viewDef.layout);
        }
      } else {
        // Fallback: If no view definition exists, try to get fields from model info
        setFields([]);
        setFormLayout(undefined);
      }
      setInitialValues(loadedDefaults);
    } catch (err: any) {
      console.error('Failed to load model fields:', err);
      // Even if view loading fails, try to show empty form
      setFields([]);
      setInitialValues({});
    } finally {
      setLoading(false);
    }
  };

  // Map backend field types to form field types
  const mapFieldType = (type?: string, widget?: string): string => {
    // Widget takes precedence for special displays
    if (widget === 'many2many_tags') return 'many2many';
    if (widget === 'statusbar') return 'select';
    if (widget === 'priority') return 'select';

    // Map field types
    switch (type?.toLowerCase()) {
      case 'char':
      case 'varchar':
        return 'text';
      case 'text':
        return 'textarea';
      case 'integer':
      case 'int':
        return 'number';
      case 'float':
      case 'decimal':
      case 'numeric':
        return 'float';
      case 'boolean':
      case 'bool':
        return 'boolean';
      case 'date':
        return 'date';
      case 'datetime':
      case 'timestamp':
        return 'datetime';
      case 'many2one':
        return 'many2one';
      case 'one2many':
        return 'one2many';
      case 'many2many':
        return 'many2many';
      case 'selection':
        return 'select';
      default:
        return 'unknown';
    }
  };

  // Extract relation model from field type or name
  const getRelationFromType = (type?: string, fieldName?: string): string | undefined => {
    if (!type || !['many2one', 'one2many', 'many2many'].includes(type.toLowerCase())) {
      return undefined;
    }

    // Common relation patterns based on field names
    const relationMap: { [key: string]: string } = {
      'user_id': 'res.users',
      'user_ids': 'res.users',
      'partner_id': 'res.partner',
      'company_id': 'res.company',
      'stage_id': 'crm.stage',
      'team_id': 'crm.team',
      'tag_ids': 'crm.tag',
      'country_id': 'res.country',
      'state_id': 'res.country.state',
      'source_id': 'utm.source',
      'medium_id': 'utm.medium',
      'campaign_id': 'utm.campaign',
      'activity_type_id': 'crm.activity.type',
      'lost_reason_id': 'crm.lost.reason',
      'activity_ids': 'crm.activity',
      'category_id': 'product.category',
      'uom_id': 'product.uom',
      'uom_categ_id': 'product.uom.categ',
    };

    return fieldName ? relationMap[fieldName] : undefined;
  };

  const loadRecord = async () => {
    if (!model || !recordId) return;

    try {
      setLoading(true);
      setError(null);

      const response = await apiClient.read(model, recordId);
      const record = response.record;

      // Generate fields from record keys
      const fieldNames = Object.keys(record).filter(key => key !== 'id');
      const generatedFields = fieldNames.map(field => ({
        name: field,
        label: field.replace(/_/g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase()),
        type: inferFieldType(record[field]) as any,
        required: false,
      }));
      
      setFields(generatedFields);
      setInitialValues(record);
    } catch (err: any) {
      setError(err?.message || 'Failed to load record');
    } finally {
      setLoading(false);
    }
  };

  const inferFieldType = (value: any): string => {
    if (value === null || value === undefined) return 'text';
    if (typeof value === 'boolean') return 'boolean';
    if (typeof value === 'number') return 'number';
    if (Array.isArray(value)) {
      // Could be many2many or one2many
      return 'text'; // Simplified - would need more logic
    }
    if (typeof value === 'string') {
      // Check if it's a date
      if (/^\d{4}-\d{2}-\d{2}/.test(value)) return 'date';
      if (/^\d{4}-\d{2}-\d{2}T/.test(value)) return 'datetime';
    }
    return 'text';
  };

  const handleSubmit = async (values: Record<string, any>) => {
    try {
      setLoading(true);
      setError(null);
      
      if (isNew) {
        await apiClient.create(model, values);
      } else {
        await apiClient.update(model, recordId!, values);
      }
      
      navigate(`/${modelPath}`);
    } catch (err: any) {
      setError(err?.message || 'Failed to save record');
    } finally {
      setLoading(false);
    }
  };

  const handleCancel = () => {
    navigate(`/${modelPath}`);
  };

  if (loading && fields.length === 0 && Object.keys(initialValues).length === 0) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center" minHeight="400px">
        <CircularProgress />
      </Box>
    );
  }

  const getTitle = () => {
    const displayName = modelDisplayName || model.replace(/\./g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase());
    if (isNew) return `New ${displayName}`;
    if (readOnly) return displayName;
    return `Edit ${displayName}`;
  };

  const handleEdit = () => {
    navigate(`/${modelPath}/${id}/edit`);
  };

  return (
    <Box sx={{ p: 3 }}>
      <Typography variant="h5" component="h1" sx={{ mb: 3 }}>
        {getTitle()}
      </Typography>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      {recordId !== undefined && (
        <WorkflowButtons model={model} recordId={recordId} onTransition={loadRecord} />
      )}

      <Paper sx={{ p: 3 }}>
        <FormView
          title=""
          fields={fields as any}
          initialValues={initialValues}
          onSubmit={readOnly ? undefined : handleSubmit}
          onCancel={handleCancel}
          loading={loading}
          readOnly={readOnly}
          onEdit={readOnly ? handleEdit : undefined}
          onchangeModel={model}
          onchangeRecordId={recordId}
          layout={formLayout}
        />
      </Paper>

      {recordId !== undefined && (
        <>
          <Paper sx={{ p: 3, mt: 2 }}>
            <AttachmentPanel model={model} recordId={recordId} />
          </Paper>
          {MAIL_THREAD_MODELS.includes(model) && (
            <Paper sx={{ p: 3, mt: 2 }}>
              <Chatter model={model} recordId={recordId} />
            </Paper>
          )}
        </>
      )}
    </Box>
  );
};

export default ModelForm;
