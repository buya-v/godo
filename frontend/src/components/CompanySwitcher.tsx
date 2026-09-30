import React, { useState, useEffect, useMemo, useRef } from 'react';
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
import { useSelector } from 'react-redux';
import { modelService } from '../services/model/modelService';
import { RootState } from '../store/store';
import { resolveEffectiveCompanyId } from '../utils/companyContext';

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
  const authUser = useSelector((state: RootState) => state.auth.user);

  // The company_id the page was opened with. Read once at mount: the switcher's
  // job is to reflect the request the list is making, not to track later
  // history entries made by unrelated navigation.
  const urlCompanyId = useMemo(() => {
    const raw = new URLSearchParams(window.location.search).get('company_id');
    if (!raw) {
      return undefined;
    }
    const parsed = Number(raw);
    return Number.isInteger(parsed) && parsed > 0 ? parsed : undefined;
  }, []);

  // Mirror the middleware's fallback: an out-of-membership company_id is
  // rejected and the user's default company is used instead. Displaying an
  // arbitrary company from the global list here is what let the switcher show
  // one company while the list showed another.
  const effectiveCompanyId = useMemo(
    () =>
      resolveEffectiveCompanyId(
        currentCompanyId ?? urlCompanyId,
        authUser?.company_id,
        authUser?.company_ids
      ),
    [currentCompanyId, urlCompanyId, authUser?.company_id, authUser?.company_ids]
  );

  const effectiveCompanyIdRef = useRef(effectiveCompanyId);
  useEffect(() => {
    effectiveCompanyIdRef.current = effectiveCompanyId;
  }, [effectiveCompanyId]);

  const [companies, setCompanies] = useState<Company[]>([]);
  const [loading, setLoading] = useState(true);
  const [selectedCompanyId, setSelectedCompanyId] = useState<number | ''>(
    effectiveCompanyId ?? ''
  );

  useEffect(() => {
    loadCompanies();
  }, []);

  useEffect(() => {
    setSelectedCompanyId(effectiveCompanyId ?? '');
  }, [effectiveCompanyId]);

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

      // Only guess a company when neither the URL nor the user's default
      // identifies one. Otherwise the selection stays with the effective
      // company the backend is using.
      if (effectiveCompanyIdRef.current === undefined && mappedCompanies.length > 0) {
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
          Loading organisations...
        </Typography>
      </Box>
    );
  }

  if (companies.length === 0) {
    return (
      <Typography variant="body2" color="text.secondary">
        No organisations available
      </Typography>
    );
  }

  return (
    <FormControl variant={variant} size={size} fullWidth={fullWidth}>
      <InputLabel id="company-switcher-label">Organisation</InputLabel>
      <Select
        labelId="company-switcher-label"
        id="company-switcher"
        value={selectedCompanyId}
        onChange={handleChange}
        label="Organisation"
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

