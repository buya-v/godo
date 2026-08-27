import React, { useState, useEffect } from 'react'
import { Box, Paper, Button, Stack } from '@mui/material'
import { modelService, ModelRecord } from '@/services/model/modelService'
import FieldWidget from '@/fields/FieldWidget'

interface FormViewProps {
  model: string
  viewId?: number
  domain?: any[]
  context?: { [key: string]: any }
  recordId?: number
}

const FormView: React.FC<FormViewProps> = ({ model, recordId }) => {
  const [record, setRecord] = useState<ModelRecord | null>(null)
  const [loading, setLoading] = useState(true)
  const [fields, setFields] = useState<string[]>([])

  useEffect(() => {
    if (recordId) {
      loadRecord()
    }
  }, [model, recordId])

  const loadRecord = async () => {
    try {
      setLoading(true)
      const data = await modelService.read(model, recordId!)
      setRecord(data)
      setFields(Object.keys(data).filter(key => key !== 'id'))
    } catch (error) {
      console.error('Failed to load record:', error)
    } finally {
      setLoading(false)
    }
  }

  const handleSave = async () => {
    if (!record) return
    
    try {
      if (record.id) {
        await modelService.write(model, [record.id], record)
      } else {
        const newRecord = await modelService.create(model, record)
        setRecord(newRecord)
      }
    } catch (error) {
      console.error('Failed to save record:', error)
    }
  }

  const handleFieldChange = (field: string, value: any) => {
    if (record) {
      setRecord({ ...record, [field]: value })
    }
  }

  if (loading) {
    return <Box>Loading...</Box>
  }

  if (!record) {
    return <Box>No record found</Box>
  }

  return (
    <Paper sx={{ p: 3 }}>
      <Stack spacing={2}>
        <Stack
          className="sticky-header"
          direction="row"
          spacing={2}
          justifyContent="flex-end"
          sx={{
            position: 'sticky',
            top: 0,
            zIndex: 1100,
            mx: -3,
            mt: -3,
            px: 3,
            py: 2,
            bgcolor: 'background.paper',
            borderBottom: 1,
            borderColor: 'divider',
            boxShadow: 1,
          }}
        >
          <Button variant="outlined">Discard</Button>
          <Button variant="contained" onClick={handleSave}>
            Save
          </Button>
        </Stack>
        {fields.map((field) => (
          <FieldWidget
            key={field}
            model={model}
            field={field}
            value={record[field]}
            onChange={(value) => handleFieldChange(field, value)}
          />
        ))}
      </Stack>
    </Paper>
  )
}

export default FormView
