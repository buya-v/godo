import React, { useState, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import ThemeToggle from '../components/ThemeToggle';
import { locale } from '../i18n/locale';
import {
  Box,
  Typography,
  Button,
  Container,
  Paper,
  AppBar,
  Toolbar,
  Avatar,
  Menu,
  MenuItem,
  ListItemIcon,
  Divider,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TablePagination,
  IconButton,
  TextField,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  CircularProgress,
  Chip,
  FormControl,
  InputLabel,
  Select,
  SelectChangeEvent,
  Tooltip,
} from '@mui/material';
import {
  Add as AddIcon,
  Logout,
  Person,
  Edit as EditIcon,
  Delete as DeleteIcon,
  Translate as TranslateIcon,
  Refresh as RefreshIcon,
} from '@mui/icons-material';

interface Translation {
  id: number;
  name: string;
  res_id?: number;
  lang: string;
  src: string;
  value: string;
  state: string;
  created_at: string;
  updated_at: string;
}

interface LocaleInfo {
  code: string;
  language: string;
  country: string;
  dateFormat: string;
  timeFormat: string;
  currency: string;
}

const Translations: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [translations, setTranslations] = useState<Translation[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedLang, setSelectedLang] = useState<string>('');
  const [availableLanguages, setAvailableLanguages] = useState<string[]>([]);
  const [supportedLocales, setSupportedLocales] = useState<LocaleInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(25);

  // Dialog state
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingTranslation, setEditingTranslation] = useState<Translation | null>(null);
  const [formName, setFormName] = useState('');
  const [formLang, setFormLang] = useState('');
  const [formValue, setFormValue] = useState('');
  const [formResId, setFormResId] = useState<string>('');

  useEffect(() => {
    setError(null);
    dispatch(clearError());
    loadAvailableLanguages();
    loadSupportedLocales();
  }, [dispatch]);

  useEffect(() => {
    loadTranslations();
  }, [page, rowsPerPage, selectedLang, searchQuery]);

  const loadAvailableLanguages = async () => {
    try {
      const response = await apiClient.customRequest<{ languages: string[] | null }>(
        '/i18n/languages',
        { method: 'GET' }
      );
      setAvailableLanguages(response.languages || []);
    } catch (err) {
      console.error('Failed to load languages:', err);
    }
  };

  const loadSupportedLocales = async () => {
    try {
      const response = await apiClient.customRequest<{ locales: LocaleInfo[] }>(
        '/i18n/locales',
        { method: 'GET' }
      );
      setSupportedLocales(response.locales || []);
    } catch (err) {
      console.error('Failed to load locales:', err);
    }
  };

  const loadTranslations = async () => {
    try {
      setLoading(true);
      setError(null);

      const params = new URLSearchParams();
      params.set('limit', rowsPerPage.toString());
      params.set('offset', (page * rowsPerPage).toString());
      if (selectedLang) params.set('lang', selectedLang);
      if (searchQuery) params.set('search', searchQuery);

      const response = await apiClient.customRequest<{
        translations: Translation[];
        total: number;
      }>(`/i18n/translations?${params.toString()}`, { method: 'GET' });

      setTranslations(response.translations || []);
      setTotal(response.total || 0);
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Failed to load translations';
      setError(message);
    } finally {
      setLoading(false);
    }
  };

  const handleCreate = () => {
    setEditingTranslation(null);
    setFormName('');
    setFormLang(selectedLang || 'en_US');
    setFormValue('');
    setFormResId('');
    setDialogOpen(true);
  };

  const handleEdit = (trans: Translation) => {
    setEditingTranslation(trans);
    setFormName(trans.name);
    setFormLang(trans.lang);
    setFormValue(trans.value);
    setFormResId(trans.res_id?.toString() || '');
    setDialogOpen(true);
  };

  const handleSave = async () => {
    try {
      setLoading(true);
      const body: Record<string, unknown> = {
        name: formName,
        lang: formLang,
        value: formValue,
      };
      if (formResId) {
        body.res_id = parseInt(formResId, 10);
      }

      await apiClient.customRequest('/i18n/translation', {
        method: 'POST',
        body: JSON.stringify(body),
      });
      setDialogOpen(false);
      loadTranslations();
      // Refresh available languages in case a new one was added
      loadAvailableLanguages();
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Failed to save translation';
      setError(message);
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (trans: Translation) => {
    if (!window.confirm(`Are you sure you want to delete this translation?`)) {
      return;
    }
    try {
      setLoading(true);
      await apiClient.customRequest(`/i18n/translation/${trans.id}`, {
        method: 'DELETE',
      });
      loadTranslations();
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Failed to delete translation';
      setError(message);
    } finally {
      setLoading(false);
    }
  };

  const handleMenuOpen = (event: React.MouseEvent<HTMLElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleMenuClose = () => {
    setAnchorEl(null);
  };

  const handleLogout = async () => {
    handleMenuClose();
    await dispatch(logout());
    navigate('/login');
  };

  const handleChangePage = (_event: unknown, newPage: number) => {
    setPage(newPage);
  };

  const handleChangeRowsPerPage = (event: React.ChangeEvent<HTMLInputElement>) => {
    setRowsPerPage(parseInt(event.target.value, 10));
    setPage(0);
  };

  const handleLangChange = (event: SelectChangeEvent) => {
    setSelectedLang(event.target.value);
    setPage(0);
  };

  const handleSearchKeyDown = (event: React.KeyboardEvent) => {
    if (event.key === 'Enter') {
      setPage(0);
      loadTranslations();
    }
  };

  const getLanguageLabel = (code: string): string => {
    const localeInfo = supportedLocales.find(l => l.code === code);
    if (localeInfo) {
      return `${localeInfo.language.toUpperCase()} (${localeInfo.country})`;
    }
    return code;
  };

  const getStateColor = (state: string): 'default' | 'success' | 'warning' | 'error' => {
    switch (state) {
      case 'translated':
        return 'success';
      case 'to_translate':
        return 'warning';
      case 'to_review':
        return 'warning';
      default:
        return 'default';
    }
  };

  // Get all possible languages (union of available and supported)
  const allLanguages = Array.from(new Set([
    ...availableLanguages,
    ...supportedLocales.map(l => l.code)
  ])).sort();

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <TranslateIcon />
            <Typography variant="h6" component="div">
              Translations
            </Typography>
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center' }}>
            <Button
              color="inherit"
              onClick={handleMenuOpen}
              startIcon={<Avatar sx={{ width: 24, height: 24 }}>{user?.name?.[0] || 'U'}</Avatar>}
            >
              {user?.name || 'User'}
            </Button>
            <Menu
              anchorEl={anchorEl}
              open={Boolean(anchorEl)}
              onClose={handleMenuClose}
            >
              <MenuItem disabled>
                <ListItemIcon>
                  <Person fontSize="small" />
                </ListItemIcon>
                {user?.name}
              </MenuItem>
              <Divider />
              <MenuItem onClick={handleLogout}>
                <ListItemIcon>
                  <Logout fontSize="small" />
                </ListItemIcon>
                Logout
              </MenuItem>
            </Menu>
            <ThemeToggle />
          </Box>
        </Toolbar>
      </AppBar>

      <Container maxWidth="xl" sx={{ mt: 4, mb: 4 }}>
        {(error || authError) && (
          <ErrorAlert
            error={error || authError || null}
            onClose={() => {
              setError(null);
              if (authError) dispatch(clearError());
            }}
          />
        )}

        <Paper sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 3 }}>
            <Typography variant="h4">Translation Management</Typography>
            <Box sx={{ display: 'flex', gap: 1 }}>
              <Tooltip title="Refresh">
                <IconButton onClick={loadTranslations} disabled={loading}>
                  <RefreshIcon />
                </IconButton>
              </Tooltip>
              <Button
                variant="contained"
                startIcon={<AddIcon />}
                onClick={handleCreate}
              >
                Add Translation
              </Button>
            </Box>
          </Box>

          <Box sx={{ display: 'flex', gap: 2, mb: 3, flexWrap: 'wrap' }}>
            <FormControl sx={{ minWidth: 200 }} size="small">
              <InputLabel>Language</InputLabel>
              <Select
                value={selectedLang}
                label="Language"
                onChange={handleLangChange}
              >
                <MenuItem value="">
                  <em>All Languages</em>
                </MenuItem>
                {allLanguages.map((lang) => (
                  <MenuItem key={lang} value={lang}>
                    {getLanguageLabel(lang)}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <TextField
              placeholder="Search translations..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              onKeyDown={handleSearchKeyDown}
              size="small"
              sx={{ minWidth: 300 }}
            />
          </Box>

          {loading && translations.length === 0 ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
              <CircularProgress />
            </Box>
          ) : (
            <>
              <TableContainer>
                <Table size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>Key (name)</TableCell>
                      <TableCell>Language</TableCell>
                      <TableCell>Source</TableCell>
                      <TableCell>Translation</TableCell>
                      <TableCell>State</TableCell>
                      <TableCell>Updated</TableCell>
                      <TableCell align="right">Actions</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {translations.length === 0 ? (
                      <TableRow>
                        <TableCell colSpan={7} align="center">
                          No translations found
                        </TableCell>
                      </TableRow>
                    ) : (
                      translations.map((trans) => (
                        <TableRow key={trans.id} hover>
                          <TableCell>
                            <Tooltip title={trans.name}>
                              <Typography
                                sx={{
                                  maxWidth: 200,
                                  overflow: 'hidden',
                                  textOverflow: 'ellipsis',
                                  whiteSpace: 'nowrap',
                                  fontFamily: 'monospace',
                                  fontSize: '0.85rem',
                                }}
                              >
                                {trans.name}
                              </Typography>
                            </Tooltip>
                            {trans.res_id && (
                              <Chip
                                label={`ID: ${trans.res_id}`}
                                size="small"
                                variant="outlined"
                                sx={{ ml: 1, height: 20 }}
                              />
                            )}
                          </TableCell>
                          <TableCell>
                            <Chip
                              label={getLanguageLabel(trans.lang)}
                              size="small"
                              color="primary"
                              variant="outlined"
                            />
                          </TableCell>
                          <TableCell>
                            <Tooltip title={trans.src || '(no source)'}>
                              <Typography
                                sx={{
                                  maxWidth: 200,
                                  overflow: 'hidden',
                                  textOverflow: 'ellipsis',
                                  whiteSpace: 'nowrap',
                                  color: trans.src ? 'inherit' : 'text.disabled',
                                }}
                              >
                                {trans.src || '(no source)'}
                              </Typography>
                            </Tooltip>
                          </TableCell>
                          <TableCell>
                            <Tooltip title={trans.value}>
                              <Typography
                                sx={{
                                  maxWidth: 250,
                                  overflow: 'hidden',
                                  textOverflow: 'ellipsis',
                                  whiteSpace: 'nowrap',
                                }}
                              >
                                {trans.value}
                              </Typography>
                            </Tooltip>
                          </TableCell>
                          <TableCell>
                            <Chip
                              label={trans.state}
                              size="small"
                              color={getStateColor(trans.state)}
                            />
                          </TableCell>
                          <TableCell>
                            <Typography variant="body2" color="text.secondary">
                              {trans.updated_at ? locale.formatDate(trans.updated_at, 'short') : '-'}
                            </Typography>
                          </TableCell>
                          <TableCell align="right">
                            <IconButton onClick={() => handleEdit(trans)} size="small">
                              <EditIcon fontSize="small" />
                            </IconButton>
                            <IconButton onClick={() => handleDelete(trans)} size="small" color="error">
                              <DeleteIcon fontSize="small" />
                            </IconButton>
                          </TableCell>
                        </TableRow>
                      ))
                    )}
                  </TableBody>
                </Table>
              </TableContainer>
              <TablePagination
                component="div"
                count={total}
                page={page}
                onPageChange={handleChangePage}
                rowsPerPage={rowsPerPage}
                onRowsPerPageChange={handleChangeRowsPerPage}
                rowsPerPageOptions={[10, 25, 50, 100]}
              />
            </>
          )}
        </Paper>
      </Container>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{editingTranslation ? 'Edit Translation' : 'Add Translation'}</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            margin="dense"
            label="Key (name)"
            fullWidth
            value={formName}
            onChange={(e) => setFormName(e.target.value)}
            disabled={!!editingTranslation}
            helperText="Format: model.field (e.g., product.product,name)"
            sx={{ mb: 2 }}
          />
          <FormControl fullWidth sx={{ mb: 2 }}>
            <InputLabel>Language</InputLabel>
            <Select
              value={formLang}
              label="Language"
              onChange={(e) => setFormLang(e.target.value)}
              disabled={!!editingTranslation}
            >
              {allLanguages.map((lang) => (
                <MenuItem key={lang} value={lang}>
                  {getLanguageLabel(lang)}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          <TextField
            margin="dense"
            label="Record ID (optional)"
            fullWidth
            value={formResId}
            onChange={(e) => setFormResId(e.target.value)}
            disabled={!!editingTranslation}
            helperText="Leave empty for model-level translations"
            type="number"
            sx={{ mb: 2 }}
          />
          <TextField
            margin="dense"
            label="Translation"
            fullWidth
            multiline
            rows={3}
            value={formValue}
            onChange={(e) => setFormValue(e.target.value)}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>Cancel</Button>
          <Button
            onClick={handleSave}
            variant="contained"
            disabled={!formName || !formLang || !formValue}
          >
            Save
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  );
};

export default Translations;
