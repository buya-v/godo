import React, { useState, useEffect } from 'react';
import {
  Select,
  MenuItem,
  FormControl,
  InputLabel,
  SelectChangeEvent,
  Box,
  Typography,
  CircularProgress,
} from '@mui/material';
import { Business as BusinessIcon } from '@mui/icons-material';
import { modelService } from '../services/model/modelService';

interface Company {
  id: number;
  name: string;
}

interface CompanySwitcherProps {
  currentCompanyId?: number;
  onCompanyChange?: (companyId: number) => void;
  variant?: 'standard' | 'outlined' | 'filled';
  size?: 'small' | 'medium';
  fullWidth?: boolean;
}

const CompanySwitcher: React.FC<CompanySwitcherProps> = ({
  currentCompanyId,
  onCompanyChange,
  variant = 'outlined',
  size = 'small',
  fullWidth = false,
}) => {
  const [companies, setCompanies] = useState<Company[]>([]);
  const [loading, setLoading] = useState(true);
  const [selectedCompanyId, setSelectedCompanyId] = useState<number | ''>(
    currentCompanyId || ''
  );

  useEffect(() => {
    loadCompanies();
  }, []);

  useEffect(() => {
    if (currentCompanyId !== undefined) {
      setSelectedCompanyId(currentCompanyId);
    }
  }, [currentCompanyId]);

  const loadCompanies = async () => {
    try {
      setLoading(true);
      const result = await modelService.searchReadWithCount('res.company', {
        fields: ['id', 'name'],
        limit: 1000, // Load all companies
        order: 'name ASC',
      });
      const mappedCompanies: Company[] = result.records.map(r => ({
        id: r.id,
        name: String(r.name || ''),
      }));
      setCompanies(mappedCompanies);

      // If no company is selected and we have companies, select the first one
      if (!selectedCompanyId && mappedCompanies.length > 0) {
        const firstCompany = mappedCompanies[0];
        setSelectedCompanyId(firstCompany.id);
        if (onCompanyChange) {
          onCompanyChange(firstCompany.id);
        }
      }
    } catch (error) {
      console.error('Failed to load companies:', error);
    } finally {
      setLoading(false);
    }
  };

  const handleChange = (event: SelectChangeEvent<number | string>) => {
    const newCompanyId = event.target.value;
    if (typeof newCompanyId === 'number') {
      setSelectedCompanyId(newCompanyId);
      
      // Update URL with company_id parameter
      const url = new URL(window.location.href);
      url.searchParams.set('company_id', newCompanyId.toString());
      window.history.pushState({}, '', url.toString());
      
      // Call callback if provided
      if (onCompanyChange) {
        onCompanyChange(newCompanyId);
      }
      
      // Trigger page reload to apply company context
      // This ensures all API calls use the new company_id
      window.location.reload();
    }
  };

  if (loading) {
    return (
      <Box display="flex" alignItems="center" gap={1}>
        <CircularProgress size={16} />
        <Typography variant="body2" color="text.secondary">
          Loading companies...
        </Typography>
      </Box>
    );
  }

  if (companies.length === 0) {
    return (
      <Typography variant="body2" color="text.secondary">
        No companies available
      </Typography>
    );
  }

  return (
    <FormControl variant={variant} size={size} fullWidth={fullWidth}>
      <InputLabel id="company-switcher-label">Company</InputLabel>
      <Select
        labelId="company-switcher-label"
        id="company-switcher"
        value={selectedCompanyId}
        onChange={handleChange}
        label="Company"
        startAdornment={<BusinessIcon sx={{ mr: 1, fontSize: 18 }} />}
        sx={{
          minWidth: fullWidth ? '100%' : 180,
        }}
      >
        {companies.map((company) => (
          <MenuItem key={company.id} value={company.id}>
            <Box display="flex" alignItems="center" gap={1}>
              <BusinessIcon fontSize="small" />
              <Typography>{company.name}</Typography>
            </Box>
          </MenuItem>
        ))}
      </Select>
    </FormControl>
  );
};

export default CompanySwitcher;

