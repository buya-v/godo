import React, { useState, useEffect } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { Container } from '@mui/material';
import FormView, { Field } from '../components/FormView';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import SuccessAlert from '../components/SuccessAlert';
import { trackRecordView } from '../components/RecentRecords';

interface Partner {
  id: number;
  name: string;
  email?: string;
  phone?: string;
  address?: string;
  city?: string;
  country?: string;
  website?: string;
  is_company: boolean;
  active: boolean;
}

const PartnerForm: React.FC = () => {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const isEdit = !!id;
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const [serverErrors, setServerErrors] = useState<Record<string, string>>({});
  const [initialValues, setInitialValues] = useState<Partial<Partner>>({});

  useEffect(() => {
    if (isEdit && id) {
      loadPartner(parseInt(id, 10));
    }
  }, [id, isEdit]);

  const loadPartner = async (partnerId: number) => {
    try {
      setLoading(true);
      const response = await apiClient.read<Partner>('res.partner', partnerId);
      setInitialValues(response.record);
      // Track record view
      trackRecordView('res.partner', partnerId, response.record?.name);
    } catch (err: any) {
      setError(err?.message || 'Failed to load partner');
    } finally {
      setLoading(false);
    }
  };

  const handleSubmit = async (values: Record<string, any>) => {
    try {
      setLoading(true);
      setError(null);
      setServerErrors({});

      if (isEdit && id) {
        await apiClient.update('res.partner', parseInt(id, 10), values);
        setSuccessMessage('Partner updated successfully');
      } else {
        await apiClient.create('res.partner', values);
        setSuccessMessage('Partner created successfully');
      }
      
      // Navigate after a short delay to show success message
      setTimeout(() => {
        navigate('/partners');
      }, 1000);
    } catch (err: any) {
      // Check if it's a constraint error
      if (err?.response?.data?.constraint_error) {
        const errorMsg = err?.response?.data?.error || err?.message || '';
        // Try to extract field-specific errors
        // For now, show general error and try to map to fields
        const newServerErrors: Record<string, string> = {};
        
        // Check for email-related errors
        if (errorMsg.toLowerCase().includes('email')) {
          if (errorMsg.toLowerCase().includes('already exists')) {
            newServerErrors.email = 'A partner with this email already exists';
          } else if (errorMsg.toLowerCase().includes('format')) {
            newServerErrors.email = 'Invalid email format';
          } else {
            newServerErrors.email = errorMsg;
          }
        }
        
        // Check for name-related errors
        if (errorMsg.toLowerCase().includes('name') && errorMsg.toLowerCase().includes('required')) {
          newServerErrors.name = 'Partner name is required';
        }
        
        // If we found field-specific errors, use them; otherwise show general error
        if (Object.keys(newServerErrors).length > 0) {
          setServerErrors(newServerErrors);
        } else {
          setError(errorMsg);
        }
      } else {
        setError(err?.message || `Failed to ${isEdit ? 'update' : 'create'} partner`);
      }
    } finally {
      setLoading(false);
    }
  };

  const handleCancel = () => {
    navigate('/partners');
  };

  const fields: Field[] = [
    {
      name: 'name',
      label: 'Name',
      type: 'text',
      required: true,
    },
    {
      name: 'email',
      label: 'Email',
      type: 'email',
      required: false,
    },
    {
      name: 'phone',
      label: 'Phone',
      type: 'text',
      required: false,
    },
    {
      name: 'address',
      label: 'Address',
      type: 'text',
      required: false,
    },
    {
      name: 'city',
      label: 'City',
      type: 'text',
      required: false,
    },
    {
      name: 'country',
      label: 'Country',
      type: 'text',
      required: false,
    },
    {
      name: 'website',
      label: 'Website',
      type: 'text',
      required: false,
    },
    {
      name: 'is_company',
      label: 'Is Company',
      type: 'boolean',
      required: false,
      defaultValue: false,
    },
    {
      name: 'active',
      label: 'Active',
      type: 'boolean',
      required: false,
      defaultValue: true,
    },
  ];

  return (
    <Container maxWidth="md" sx={{ mt: 4, mb: 4 }}>
      {error && (
        <ErrorAlert 
          error={error} 
          onClose={() => setError(null)} 
        />
      )}
      {successMessage && (
        <SuccessAlert 
          message={successMessage} 
          onClose={() => setSuccessMessage(null)} 
        />
      )}
      
      <FormView
        title={isEdit ? 'Edit Partner' : 'Create Partner'}
        fields={fields}
        initialValues={initialValues}
        onSubmit={handleSubmit}
        onCancel={handleCancel}
        loading={loading}
        submitLabel={isEdit ? 'Update' : 'Create'}
        serverErrors={serverErrors}
        model="res.partner"
        recordId={isEdit && id ? parseInt(id, 10) : undefined}
      />
    </Container>
  );
};

export default PartnerForm;

