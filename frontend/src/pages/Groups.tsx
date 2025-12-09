import React, { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import ListView, { Column } from '../components/ListView';
import SearchBar from '../components/SearchBar';
import PermissionGuard from '../components/PermissionGuard';
import {
  Box,
  Typography,
  Button,
  Chip,
} from '@mui/material';
import { Add as AddIcon } from '@mui/icons-material';

interface Group {
  id: number;
  name: string;
  comment?: string;
  category_id?: number;
  active?: boolean;
}

const Groups: React.FC = () => {
  const navigate = useNavigate();
  const [groups, setGroups] = useState<Group[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(10);
  const [totalCount, setTotalCount] = useState(0);
  const [searchQuery, setSearchQuery] = useState('');

  useEffect(() => {
    loadGroups();
  }, [page, rowsPerPage, searchQuery]);

  const loadGroups = async () => {
    try {
      setLoading(true);
      setError(null);

      // Build domain for search
      const domain: any[] = [];
      if (searchQuery) {
        domain.push(['name', 'ilike', searchQuery]);
      }

      const response = await apiClient.searchRead<Group>('res.groups', {
        domain,
        fields: ['id', 'name', 'comment', 'category_id'],
        limit: rowsPerPage,
        offset: page * rowsPerPage,
      }).catch((err) => {
        const isPermissionError = err?.message?.includes('access denied') || 
                                  err?.message?.includes('permission');
        if (!isPermissionError) {
          console.error('Failed to load groups:', err);
        }
        return { records: [], count: 0 };
      });

      setGroups(response.records);
      setTotalCount(response.count || 0);
    } catch (err: any) {
      setError(err.message || 'Failed to load groups');
    } finally {
      setLoading(false);
    }
  };

  const handleCreate = () => {
    navigate('/groups/new');
  };

  const handleEdit = (id: number) => {
    navigate(`/groups/${id}/edit`);
  };

  const handleDelete = async (id: number) => {
    if (!window.confirm('Are you sure you want to delete this group?')) {
      return;
    }

    try {
      setLoading(true);
      setError(null);
      await apiClient.delete('res.groups', id);
      loadGroups();
    } catch (err: any) {
      setError(err.message || 'Failed to delete group');
    } finally {
      setLoading(false);
    }
  };

  const columns: Column[] = [
    { id: 'id', label: 'ID', minWidth: 80 },
    { id: 'name', label: 'Name', minWidth: 200 },
    { id: 'comment', label: 'Comment', minWidth: 300 },
  ];

  return (
    <Box sx={{ p: 3 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 3 }}>
        <Typography variant="h4">User Groups</Typography>
        <PermissionGuard model="res.groups" permission="create">
          <Button
            variant="contained"
            startIcon={<AddIcon />}
            onClick={handleCreate}
          >
            Add Group
          </Button>
        </PermissionGuard>
      </Box>

      {error && <ErrorAlert error={error} onClose={() => setError(null)} />}

      <Box sx={{ mb: 2 }}>
        <SearchBar
          value={searchQuery}
          onChange={setSearchQuery}
          placeholder="Search groups..."
        />
      </Box>

      <ListView
        model="res.groups"
        columns={columns}
        data={groups}
        loading={loading}
        page={page}
        rowsPerPage={rowsPerPage}
        totalCount={totalCount}
        onPageChange={setPage}
        onRowsPerPageChange={(newRowsPerPage) => {
          setRowsPerPage(newRowsPerPage);
          setPage(0);
        }}
        onEdit={handleEdit}
        onDelete={handleDelete}
        emptyMessage="No groups found"
      />
    </Box>
  );
};

export default Groups;

