import React, { useEffect, useState } from 'react';
import { Box, Button, Chip, Paper, Stack } from '@mui/material';
import { modelService, ModelRecord } from '@/services/model/modelService';
import FieldWidget from '@/fields/FieldWidget';

interface FormContext {
  status_field?: string;
  status_values?: string[];
}

interface FormViewProps {
  model: string;
  viewId?: number;
  domain?: unknown[];
  context?: FormContext;
  recordId?: number;
}

const FormView: React.FC<FormViewProps> = ({ model, recordId, context = {} }) => {
  const [record, setRecord] = useState<ModelRecord | null>(null);
  const [savedRecord, setSavedRecord] = useState<ModelRecord | null>(null);
  const [loading, setLoading] = useState(true);
  const [fields, setFields] = useState<string[]>([]);

  useEffect(() => {
    let active = true;
    const load = async () => {
      setLoading(true);
      try {
        const data = recordId ? await modelService.read(model, recordId) : ({ id: 0 } as ModelRecord);
        if (!active) return;
        setRecord(data);
        setSavedRecord(data);
        setFields(Object.keys(data).filter(key => key !== 'id'));
      } catch (error) {
        console.error('Failed to load record:', error);
        if (active) { setRecord(null); setSavedRecord(null); }
      } finally {
        if (active) setLoading(false);
      }
    };
    void load();
    return () => { active = false; };
  }, [model, recordId]);

  const handleSave = async () => {
    if (!record) return;
    try {
      const persisted = record.id
        ? (await modelService.write(model, [record.id], record), record)
        : await modelService.create(model, record);
      setRecord(persisted);
      setSavedRecord(persisted);
    } catch (error) {
      console.error('Failed to save record:', error);
    }
  };

  const handleDiscard = () => {
    if (savedRecord) setRecord({ ...savedRecord });
  };

  if (loading) return <Box>Loading...</Box>;
  if (!record) return <Box>No record found</Box>;

  const statusField = context.status_field;
  const statuses = context.status_values || [];

  return (
    <Box data-testid="form-scroll-container" sx={{ maxHeight: '100%', overflowY: 'auto' }}>
      <Paper sx={{ p: 3 }}>
        <Stack spacing={2}>
          <Stack data-testid="form-actions" direction="row" spacing={2} justifyContent="flex-end"
            sx={{ position: 'sticky', top: 0, zIndex: 2, mx: -3, mt: -3, px: 3, py: 2, bgcolor: 'background.paper', borderBottom: 1, borderColor: 'divider', boxShadow: 1 }}>
            <Button variant="outlined" onClick={handleDiscard}>Discard</Button>
            <Button variant="contained" onClick={handleSave}>Save</Button>
          </Stack>
          {statusField && statuses.length > 0 && (
            <Stack direction="row" spacing={1} aria-label="Status pipeline">
              {statuses.map(status => <Chip key={status} label={status} color={record[statusField] === status ? 'primary' : 'default'} />)}
            </Stack>
          )}
          {fields.map(field => <FieldWidget key={field} model={model} field={field} value={record[field]}
            onChange={value => setRecord(current => current ? { ...current, [field]: value } : current)} />)}
        </Stack>
      </Paper>
    </Box>
  );
};

export default FormView;
