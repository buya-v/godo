import React, { useState, useEffect } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { Container } from '@mui/material';
import FormView, { Field } from '../components/FormView';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import SuccessAlert from '../components/SuccessAlert';
import { trackRecordView } from '../components/RecentRecords';

interface Product {
  id: number;
  name: string;
  description?: string;
  list_price?: number;
  standard_price?: number;
  categ_id?: number;
  type?: string;
  sale_ok?: boolean;
  purchase_ok?: boolean;
  active: boolean;
  barcode?: string;
  default_code?: string;
  uom_id?: number;
}

const ProductForm: React.FC = () => {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const isEdit = !!id;
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const [serverErrors, setServerErrors] = useState<Record<string, string>>({});
  const [initialValues, setInitialValues] = useState<Partial<Product>>({});
  const [categories, setCategories] = useState<Array<{ id: number; name: string }>>([]);
  const [uoms, setUoms] = useState<Array<{ id: number; name: string }>>([]);

  useEffect(() => {
    if (isEdit && id) {
      loadProduct(parseInt(id, 10));
    }
    loadCategories();
    loadUoms();
  }, [id, isEdit]);

  const loadProduct = async (productId: number) => {
    try {
      setLoading(true);
      const response = await apiClient.read<Product>('product.product', productId);
      setInitialValues(response.record);
      // Track record view
      trackRecordView('product.product', productId, response.record?.name);
    } catch (err: any) {
      setError(err?.message || 'Failed to load product');
    } finally {
      setLoading(false);
    }
  };

  const loadCategories = async () => {
    try {
      const response = await apiClient.searchRead<{ id: number; name: string }>('product.category', {
        domain: [],
        fields: ['id', 'name'],
        limit: 1000,
      });
      setCategories(response.records);
    } catch (err: any) {
      // Handle expected errors silently (module not installed, table doesn't exist)
      setCategories([]);
    }
  };

  const loadUoms = async () => {
    try {
      const response = await apiClient.searchRead<{ id: number; name: string }>('product.uom', {
        domain: [],
        fields: ['id', 'name'],
        limit: 1000,
      });
      setUoms(response.records);
    } catch (err: any) {
      // Handle expected errors silently (module not installed, table doesn't exist)
      setUoms([]);
    }
  };

  const handleSubmit = async (values: Record<string, any>) => {
    try {
      setLoading(true);
      setError(null);
      setServerErrors({});

      // Convert string numbers to actual numbers, remove if empty/invalid
      if (values.list_price !== undefined && values.list_price !== null && values.list_price !== '') {
        const price = typeof values.list_price === 'string' ? parseFloat(values.list_price) : values.list_price;
        if (!isNaN(price) && isFinite(price)) {
          values.list_price = price;
        } else {
          delete values.list_price; // Remove invalid value
        }
      } else {
        delete values.list_price; // Remove empty/null values
      }
      
      if (values.standard_price !== undefined && values.standard_price !== null && values.standard_price !== '') {
        const price = typeof values.standard_price === 'string' ? parseFloat(values.standard_price) : values.standard_price;
        if (!isNaN(price) && isFinite(price)) {
          values.standard_price = price;
        } else {
          delete values.standard_price; // Remove invalid value
        }
      } else {
        delete values.standard_price; // Remove empty/null values
      }
      
      // Convert many2one fields: empty string or null should be null/undefined, otherwise convert to integer
      if (values.categ_id !== undefined && values.categ_id !== null && values.categ_id !== '') {
        const categId = typeof values.categ_id === 'string' ? parseInt(values.categ_id, 10) : values.categ_id;
        if (!isNaN(categId)) {
          values.categ_id = categId;
        } else {
          delete values.categ_id; // Remove invalid value
        }
      } else {
        delete values.categ_id; // Remove empty/null values
      }
      
      if (values.uom_id !== undefined && values.uom_id !== null && values.uom_id !== '') {
        const uomId = typeof values.uom_id === 'string' ? parseInt(values.uom_id, 10) : values.uom_id;
        if (!isNaN(uomId)) {
          values.uom_id = uomId;
        } else {
          delete values.uom_id; // Remove invalid value
        }
      } else {
        delete values.uom_id; // Remove empty/null values
      }

      if (isEdit && id) {
        await apiClient.update('product.product', parseInt(id, 10), values);
        setSuccessMessage('Product updated successfully');
      } else {
        await apiClient.create('product.product', values);
        setSuccessMessage('Product created successfully');
      }
      
      setTimeout(() => {
        navigate('/products');
      }, 1000);
    } catch (err: any) {
      if (err?.response?.data?.constraint_error) {
        const errorMsg = err?.response?.data?.error || err?.message || '';
        const newServerErrors: Record<string, string> = {};
        
        if (errorMsg.toLowerCase().includes('name') && errorMsg.toLowerCase().includes('required')) {
          newServerErrors.name = 'Product name is required';
        }
        
        if (Object.keys(newServerErrors).length > 0) {
          setServerErrors(newServerErrors);
        } else {
          setError(errorMsg);
        }
      } else {
        setError(err?.message || `Failed to ${isEdit ? 'update' : 'create'} product`);
      }
    } finally {
      setLoading(false);
    }
  };

  const handleCancel = () => {
    navigate('/products');
  };

  const fields: Field[] = [
    {
      name: 'name',
      label: 'Product Name',
      type: 'text',
      required: true,
    },
    {
      name: 'default_code',
      label: 'Internal Reference',
      type: 'text',
      required: false,
    },
    {
      name: 'barcode',
      label: 'Barcode',
      type: 'text',
      required: false,
    },
    {
      name: 'description',
      label: 'Description',
      type: 'textarea',
      required: false,
    },
    {
      name: 'categ_id',
      label: 'Product Category',
      type: 'many2one',
      required: false,
      relation: 'product.category',
      options: categories.map(c => ({ value: c.id, label: c.name })),
    },
    {
      name: 'type',
      label: 'Product Type',
      type: 'select',
      required: false,
      options: [
        { value: 'consu', label: 'Consumable' },
        { value: 'service', label: 'Service' },
        { value: 'product', label: 'Storable Product' },
      ],
      defaultValue: 'consu',
    },
    {
      name: 'uom_id',
      label: 'Unit of Measure',
      type: 'many2one',
      required: false,
      relation: 'product.uom',
      options: uoms.map(u => ({ value: u.id, label: u.name })),
    },
    {
      name: 'list_price',
      label: 'Sales Price',
      type: 'float',
      required: false,
    },
    {
      name: 'standard_price',
      label: 'Cost',
      type: 'float',
      required: false,
    },
    {
      name: 'sale_ok',
      label: 'Can be Sold',
      type: 'boolean',
      required: false,
      defaultValue: true,
    },
    {
      name: 'purchase_ok',
      label: 'Can be Purchased',
      type: 'boolean',
      required: false,
      defaultValue: true,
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
        title={isEdit ? 'Edit Product' : 'Create Product'}
        fields={fields}
        initialValues={initialValues}
        onSubmit={handleSubmit}
        onCancel={handleCancel}
        loading={loading}
        submitLabel={isEdit ? 'Update' : 'Create'}
        serverErrors={serverErrors}
      />
    </Container>
  );
};

export default ProductForm;

