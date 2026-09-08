import React, { useState, useEffect } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { useSelector } from 'react-redux';
import { RootState } from '../store/store';
import { Container, Box, FormControl, InputLabel, Select, MenuItem, Chip, OutlinedInput } from '@mui/material';
import FormView, { Field } from '../components/FormView';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import { i18n } from '../i18n';
import { trackRecordView } from '../components/RecentRecords';

interface User {
  id: number;
  name: string;
  login: string;
  email?: string;
  password?: string;
  active: boolean;
  groups_ids?: number[];
  lang?: string;
}

interface Group {
  id: number;
  name: string;
}

const UserForm: React.FC = () => {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const { user: currentUser } = useSelector((state: RootState) => state.auth);
  const isEdit = !!id;
  const isOwnProfile = isEdit && currentUser && id && parseInt(id, 10) === currentUser.id;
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
      // Track record view
      trackRecordView('res.users', userId, user?.name || user?.login);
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
      // Group memberships are persisted through their relation endpoint;
      // never send the UI-only `groups_ids` helper to the users table.
      delete values.groups_ids;

      if (isEdit && id) {
        await apiClient.update('res.users', parseInt(id, 10), values);
        
        // If user updated their own profile and changed language, apply it
        if (isOwnProfile && values.lang && values.lang !== currentUser?.lang) {
          i18n.setLanguage(values.lang);
          // Reload translations for the new language
          await i18n.loadTranslations(values.lang);
        }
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
    {
      name: 'lang',
      label: 'Language',
      type: 'select',
      required: false,
      options: [
        { value: 'en_US', label: 'English (US)' },
        { value: 'en_GB', label: 'English (UK)' },
        { value: 'fr_FR', label: 'French' },
        { value: 'de_DE', label: 'German' },
        { value: 'es_ES', label: 'Spanish' },
        { value: 'it_IT', label: 'Italian' },
        { value: 'pt_PT', label: 'Portuguese' },
        { value: 'nl_NL', label: 'Dutch' },
        { value: 'ru_RU', label: 'Russian' },
        { value: 'zh_CN', label: 'Chinese (Simplified)' },
        { value: 'ja_JP', label: 'Japanese' },
        { value: 'ko_KR', label: 'Korean' },
      ],
      defaultValue: 'en_US',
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
        title={isOwnProfile ? 'My Profile' : (isEdit ? 'Edit User' : 'Create User')}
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
