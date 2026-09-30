import React, { useState, useEffect } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { Container } from '@mui/material';
import FormView, { Field } from '../components/FormView';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';

interface Company {
  id: number;
  name: string;
  email?: string;
  phone?: string;
  website?: string;
  logo?: string;
  vat?: string;
  company_registry?: string;
  active: boolean;
}

const CompanyForm: React.FC = () => {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const isEdit = !!id;
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [initialValues, setInitialValues] = useState<Partial<Company>>({});

  useEffect(() => {
    if (isEdit && id) {
      loadCompany(parseInt(id, 10));
    }
  }, [id, isEdit]);

  const loadCompany = async (companyId: number) => {
    try {
      setLoading(true);
      const response = await apiClient.read<Company>('res.company', companyId);
      setInitialValues(response.record);
    } catch (err: any) {
      setError(err?.message || 'Failed to load organisation');
    } finally {
      setLoading(false);
    }
  };

  const handleSubmit = async (values: Record<string, any>) => {
    try {
      setLoading(true);
      setError(null);

      if (isEdit && id) {
        await apiClient.update('res.company', parseInt(id, 10), values);
      } else {
        await apiClient.create('res.company', values);
      }
      
      navigate('/companies');
    } catch (err: any) {
      setError(err?.message || `Failed to ${isEdit ? 'update' : 'create'} organisation`);
    } finally {
      setLoading(false);
    }
  };

  const handleCancel = () => {
    navigate('/companies');
  };

  const fields: Field[] = [
    {
      name: 'name',
      label: 'Organisation Name',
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
      name: 'website',
      label: 'Website',
      type: 'text',
      required: false,
    },
    {
      name: 'logo',
      label: 'Logo URL',
      type: 'text',
      required: false,
    },
    {
      name: 'vat',
      label: 'Tax ID',
      type: 'text',
      required: false,
    },
    {
      name: 'company_registry',
      label: 'Registration Number',
      type: 'text',
      required: false,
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
      
      <FormView
        title={isEdit ? 'Edit Organisation' : 'Create Organisation'}
        fields={fields}
        initialValues={initialValues}
        onSubmit={handleSubmit}
        onCancel={handleCancel}
        loading={loading}
        submitLabel={isEdit ? 'Update' : 'Create'}
      />
    </Container>
  );
};

export default CompanyForm;

