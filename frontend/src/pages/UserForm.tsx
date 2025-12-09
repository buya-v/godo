import React, { useState, useEffect } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { Container, Box, Typography, Alert, FormControl, InputLabel, Select, MenuItem, Chip, OutlinedInput } from '@mui/material';
import FormView, { Field } from '../components/FormView';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';

interface User {
  id: number;
  name: string;
  login: string;
  email?: string;
  password?: string;
  active: boolean;
  groups_ids?: number[];
}

interface Group {
  id: number;
  name: string;
}

const UserForm: React.FC = () => {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const isEdit = !!id;
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [initialValues, setInitialValues] = useState<Partial<User>>({});
  const [groups, setGroups] = useState<Group[]>([]);
  const [selectedGroups, setSelectedGroups] = useState<number[]>([]);

  useEffect(() => {
    loadGroups();
    if (isEdit && id) {
      loadUser(parseInt(id, 10));
    }
  }, [id, isEdit]);

  const loadGroups = async () => {
    try {
      const response = await apiClient.searchRead<Group>('res.groups', {
        domain: [],
        fields: ['id', 'name'],
        limit: 1000,
      }).catch(() => ({ records: [], count: 0 }));
      setGroups(response.records);
    } catch (err) {
      // Silently fail - groups will just be empty
    }
  };

  const loadUser = async (userId: number) => {
    try {
      setLoading(true);
      const response = await apiClient.read<User>('res.users', userId);
      const user = response.record;
      setInitialValues(user);
      
      // Load user's groups
      // groups_ids can be an array or a Many2many field format [id, name]
      let groupIds: number[] = [];
      if (user.groups_ids) {
        if (Array.isArray(user.groups_ids)) {
          groupIds = user.groups_ids.map((g: any) => {
            if (Array.isArray(g)) {
              return g[0]; // Many2many format: [id, name]
            }
            return typeof g === 'number' ? g : parseInt(g);
          }).filter((id: number) => !isNaN(id));
        }
      }
      setSelectedGroups(groupIds);
    } catch (err: any) {
      setError(err?.message || 'Failed to load user');
    } finally {
      setLoading(false);
    }
  };

  const handleSubmit = async (values: Record<string, any>) => {
    try {
      setLoading(true);
      setError(null);

      // Don't send password if it's empty (for edit mode)
      if (isEdit && !values.password) {
        delete values.password;
      }

      // Add groups_ids - format as PostgreSQL array string: {1,2,3}
      if (selectedGroups.length > 0) {
        values.groups_ids = `{${selectedGroups.join(',')}}`;
      } else {
        values.groups_ids = null;
      }

      if (isEdit && id) {
        await apiClient.update('res.users', parseInt(id, 10), values);
      } else {
        // Set default password if not provided
        if (!values.password) {
          values.password = 'admin'; // Default password for new users
        }
        await apiClient.create('res.users', values);
      }
      
      navigate('/');
    } catch (err: any) {
      setError(err?.message || `Failed to ${isEdit ? 'update' : 'create'} user`);
    } finally {
      setLoading(false);
    }
  };

  const handleCancel = () => {
    navigate('/');
  };

  const fields: Field[] = [
    {
      name: 'name',
      label: 'Name',
      type: 'text',
      required: true,
    },
    {
      name: 'login',
      label: 'Login',
      type: 'text',
      required: true,
      readonly: isEdit, // Login cannot be changed after creation
    },
    {
      name: 'email',
      label: 'Email',
      type: 'email',
      required: false,
    },
    {
      name: 'password',
      label: 'Password',
      type: 'password',
      required: !isEdit, // Required only for new users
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
        title={isEdit ? 'Edit User' : 'Create User'}
        fields={fields}
        initialValues={initialValues}
        onSubmit={handleSubmit}
        onCancel={handleCancel}
        loading={loading}
        submitLabel={isEdit ? 'Update' : 'Create'}
        customFields={
          <Box sx={{ mt: 2 }}>
            <FormControl fullWidth>
              <InputLabel>Groups</InputLabel>
              <Select
                multiple
                value={selectedGroups}
                onChange={(e) => {
                  const value = e.target.value;
                  setSelectedGroups(typeof value === 'string' ? [] : value as number[]);
                }}
                input={<OutlinedInput label="Groups" />}
                renderValue={(selected) => (
                  <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                    {selected.map((groupId) => {
                      const group = groups.find(g => g.id === groupId);
                      return (
                        <Chip key={groupId} label={group?.name || groupId} size="small" />
                      );
                    })}
                  </Box>
                )}
              >
                {groups.map((group) => (
                  <MenuItem key={group.id} value={group.id}>
                    {group.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Box>
        }
      />
    </Container>
  );
};

export default UserForm;

