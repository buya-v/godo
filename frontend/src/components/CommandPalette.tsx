import React, { useEffect, useRef, useState } from 'react';
import { Alert, Box, CircularProgress, Dialog, DialogContent, DialogTitle, List, ListItemButton, ListItemText, TextField, Typography } from '@mui/material';
import { useNavigate } from 'react-router-dom';
import useCommandPalette from '../hooks/useCommandPalette';
import { modelService } from '../services/model/modelService';

interface PaletteResult { id: string; label: string; description: string; path: string }

const navigationResults: PaletteResult[] = [
  { id: 'nav-partners', label: 'Partners', description: 'Open partners', path: '/partners' },
  { id: 'nav-products', label: 'Products', description: 'Open products', path: '/products' },
  { id: 'nav-companies', label: 'Organisations', description: 'Open organisations', path: '/companies' },
  { id: 'nav-users', label: 'Users', description: 'Open users', path: '/users' },
  { id: 'nav-apps', label: 'Apps', description: 'Open installed apps', path: '/apps' },
];
const recordSources = [
  { model: 'res.partner', label: 'Partner', path: '/partners' },
  { model: 'product.product', label: 'Product', path: '/products' },
  { model: 'res.company', label: 'Organisation', path: '/companies' },
];

const CommandPalette: React.FC = () => {
  const { isOpen, close } = useCommandPalette();
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<PaletteResult[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const requestId = useRef(0);

  useEffect(() => {
    if (!isOpen) { setQuery(''); setResults([]); setError(''); return; }
    if (!query.trim()) { setResults(navigationResults); setActiveIndex(0); return; }
    const currentRequest = ++requestId.current;
    const timer = window.setTimeout(async () => {
      setLoading(true); setError('');
      try {
        const term = query.trim().toLowerCase();
        const navigation = navigationResults.filter(result => `${result.label} ${result.description}`.toLowerCase().includes(term));
        const groups = await Promise.all(recordSources.map(async source => {
          const records = await modelService.searchRead(source.model, { domain: [['name', 'ilike', query.trim()]], fields: ['id', 'name'], limit: 5 });
          return records.map(record => ({ id: `${source.model}-${record.id}`, label: String(record.name || `${source.label} #${record.id}`), description: source.label, path: `${source.path}/${record.id}/edit` }));
        }));
        if (currentRequest === requestId.current) { setResults([...navigation, ...groups.flat()]); setActiveIndex(0); }
      } catch (searchError) {
        if (currentRequest === requestId.current) { setResults([]); setError(searchError instanceof Error ? searchError.message : 'Search failed'); }
      } finally { if (currentRequest === requestId.current) setLoading(false); }
    }, 200);
    return () => window.clearTimeout(timer);
  }, [isOpen, query]);

  const selectResult = (result: PaletteResult) => { close(); navigate(result.path); };
  const handleKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown') { event.preventDefault(); setActiveIndex(index => results.length ? (index + 1) % results.length : 0); }
    else if (event.key === 'ArrowUp') { event.preventDefault(); setActiveIndex(index => results.length ? (index - 1 + results.length) % results.length : 0); }
    else if (event.key === 'Enter' && results[activeIndex]) { event.preventDefault(); selectResult(results[activeIndex]); }
    else if (event.key === 'Escape') close();
  };

  return (
    <Dialog open={isOpen} onClose={close} fullWidth maxWidth="sm" aria-labelledby="command-palette-title">
      <DialogTitle id="command-palette-title">Global Command Palette</DialogTitle>
      <DialogContent>
        <TextField autoFocus fullWidth label="Search commands, models, and records" placeholder="Search commands..." value={query}
          onChange={event => setQuery(event.target.value)} onKeyDown={handleKeyDown}
          inputProps={{ 'aria-controls': 'command-palette-results', 'aria-activedescendant': results[activeIndex]?.id }} />
        {loading && <Box sx={{ py: 2, textAlign: 'center' }}><CircularProgress size={24} aria-label="Searching" /></Box>}
        {error && <Alert severity="error" sx={{ mt: 2 }}>{error}</Alert>}
        {!loading && !error && query && results.length === 0 && <Typography sx={{ py: 2 }}>No results found</Typography>}
        <List id="command-palette-results" role="listbox">
          {results.map((result, index) => <ListItemButton key={result.id} id={result.id} role="option" selected={index === activeIndex}
            onMouseEnter={() => setActiveIndex(index)} onClick={() => selectResult(result)}><ListItemText primary={result.label} secondary={result.description} /></ListItemButton>)}
        </List>
      </DialogContent>
    </Dialog>
  );
};

export default CommandPalette;
