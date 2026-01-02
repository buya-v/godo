import React, { useState, useEffect } from 'react';
import {
	Container,
	Box,
	Typography,
	Paper,
	Grid,
	Card,
	CardContent,
	Chip,
	Button,
	Dialog,
	DialogTitle,
	DialogContent,
	DialogContentText,
	DialogActions,
	TextField,
	InputAdornment,
	FormControl,
	InputLabel,
	Select,
	MenuItem,
	CircularProgress,
	Alert,
	IconButton,
	Tooltip,
	Link,
} from '@mui/material';
import {
	Apps as AppsIcon,
	InstallDesktop as InstallIcon,
	DeleteOutline as UninstallIcon,
	Search as SearchIcon,
	Info as InfoIcon,
	Refresh as RefreshIcon,
	Category as CategoryIcon,
} from '@mui/icons-material';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import SuccessAlert from '../components/SuccessAlert';

interface Module {
	name: string;
	version: string;
	description: string;
	author: string;
	website: string;
	category: string;
	license: string;
	application: boolean;
	auto_install: boolean;
	depends: string[];
	state: string;
	installed: boolean;
	can_uninstall: boolean;
	dependents?: string[];
}

const Apps: React.FC = () => {
	const [modules, setModules] = useState<Module[]>([]);
	const [filteredModules, setFilteredModules] = useState<Module[]>([]);
	const [loading, setLoading] = useState(true);
	const [error, setError] = useState<string | null>(null);
	const [successMessage, setSuccessMessage] = useState<string | null>(null);
	const [searchTerm, setSearchTerm] = useState('');
	const [categoryFilter, setCategoryFilter] = useState<string>('all');
	const [stateFilter, setStateFilter] = useState<string>('all');
	const [actionDialog, setActionDialog] = useState<{
		open: boolean;
		module: Module | null;
		action: 'install' | 'uninstall' | null;
	}>({ open: false, module: null, action: null });
	const [actionLoading, setActionLoading] = useState(false);

	useEffect(() => {
		// Wait a bit to ensure auth state is loaded
		const timer = setTimeout(() => {
			loadModules();
		}, 100);
		return () => clearTimeout(timer);
	}, []);

	useEffect(() => {
		filterModules();
	}, [modules, searchTerm, categoryFilter, stateFilter]);

	const loadModules = async () => {
		try {
			setLoading(true);
			setError(null);
		// Check if token exists
		const token = localStorage.getItem('auth_token');
		if (!token) {
			setError('Please log in to view modules');
			setModules([]);
			setLoading(false);
			return;
		}
		
			const data = await apiClient.customRequest<{ modules: Module[]; count: number }>('/modules');
		setModules(data.modules || []);
		if (!data.modules || data.modules.length === 0) {
			console.warn('[Apps] No modules found in response');
		}
	} catch (err: any) {
		console.error('[Apps] Failed to load modules:', err);
		const errorMessage = err?.message || err?.error || 'Failed to load modules';
		
		// Check if it's an authentication error
		if (errorMessage.includes('authentication required') || errorMessage.includes('401') || errorMessage.includes('403')) {
			setError('Authentication required. Please log in again.');
			// Optionally redirect to login after showing error
			setTimeout(() => {
				if (window.location.pathname !== '/login') {
					window.location.href = '/login';
				}
			}, 2000);
		} else {
			setError(errorMessage);
		}
		
		// Set empty array on error so UI can render
		setModules([]);
		} finally {
			setLoading(false);
		}
	};

	const filterModules = () => {
		if (!modules || modules.length === 0) {
			setFilteredModules([]);
			return;
		}

		let filtered = [...modules];

		// Search filter
		if (searchTerm) {
			const term = searchTerm.toLowerCase();
			filtered = filtered.filter(
				(mod) =>
					mod.name?.toLowerCase().includes(term) ||
					mod.description?.toLowerCase().includes(term) ||
					mod.category?.toLowerCase().includes(term)
			);
		}

		// Category filter
		if (categoryFilter !== 'all') {
			filtered = filtered.filter((mod) => mod.category === categoryFilter);
		}

		// State filter
		if (stateFilter !== 'all') {
			filtered = filtered.filter((mod) => mod.state === stateFilter);
		}

		setFilteredModules(filtered);
	};

	const handleInstall = async (module: Module) => {
		setActionDialog({ open: true, module, action: 'install' });
	};

	const handleUninstall = async (module: Module) => {
		setActionDialog({ open: true, module, action: 'uninstall' });
	};

	const confirmAction = async () => {
		if (!actionDialog.module || !actionDialog.action) return;

		try {
			setActionLoading(true);
			const endpoint =
				actionDialog.action === 'install'
					? `/modules/${actionDialog.module.name}/install`
					: `/modules/${actionDialog.module.name}/uninstall`;

			await apiClient.customRequest<{ message: string; module: string }>(endpoint, {
				method: 'POST',
			});

			setSuccessMessage(
				`Module ${actionDialog.action === 'install' ? 'installed' : 'uninstalled'} successfully`
			);
			setActionDialog({ open: false, module: null, action: null });
			await loadModules();
		} catch (err: any) {
			setError(err?.message || `Failed to ${actionDialog.action} module`);
		} finally {
			setActionLoading(false);
		}
	};

	const categories = Array.from(new Set(modules.map((m) => m.category).filter(Boolean)));

	const getStateColor = (state: string, installed: boolean) => {
		if (installed) return 'success';
		return 'default';
	};

	const getStateLabel = (state: string, installed: boolean) => {
		if (installed) return 'Installed';
		return 'Not Installed';
	};

	return (
		<Container maxWidth="xl" sx={{ mt: 4, mb: 4 }}>
			<Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 3 }}>
				<Typography variant="h4" component="h1">
					<AppsIcon sx={{ mr: 1, verticalAlign: 'middle' }} />
					Apps
				</Typography>
				<Button
					variant="outlined"
					startIcon={<RefreshIcon />}
					onClick={loadModules}
					disabled={loading}
				>
					Refresh
				</Button>
			</Box>

			{error && <ErrorAlert error={error} onClose={() => setError(null)} />}
			{successMessage && (
				<SuccessAlert message={successMessage} onClose={() => setSuccessMessage(null)} />
			)}

			{/* Filters */}
			<Paper sx={{ p: 2, mb: 3 }}>
				<Grid container spacing={2} alignItems="center">
					<Grid item xs={12} md={4}>
						<TextField
							fullWidth
							placeholder="Search modules..."
							value={searchTerm}
							onChange={(e) => setSearchTerm(e.target.value)}
							InputProps={{
								startAdornment: (
									<InputAdornment position="start">
										<SearchIcon />
									</InputAdornment>
								),
							}}
						/>
					</Grid>
					<Grid item xs={12} md={4}>
						<FormControl fullWidth>
							<InputLabel>Category</InputLabel>
							<Select
								value={categoryFilter}
								label="Category"
								onChange={(e) => setCategoryFilter(e.target.value)}
							>
								<MenuItem value="all">All Categories</MenuItem>
								{categories.map((cat) => (
									<MenuItem key={cat} value={cat}>
										{cat}
									</MenuItem>
								))}
							</Select>
						</FormControl>
					</Grid>
					<Grid item xs={12} md={4}>
						<FormControl fullWidth>
							<InputLabel>Status</InputLabel>
							<Select
								value={stateFilter}
								label="Status"
								onChange={(e) => setStateFilter(e.target.value)}
							>
								<MenuItem value="all">All Status</MenuItem>
								<MenuItem value="installed">Installed</MenuItem>
								<MenuItem value="uninstalled">Not Installed</MenuItem>
							</Select>
						</FormControl>
					</Grid>
				</Grid>
			</Paper>

			{/* Modules Grid */}
			{loading ? (
				<Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
					<CircularProgress />
				</Box>
			) : filteredModules.length === 0 ? (
				<Paper sx={{ p: 4, textAlign: 'center' }}>
					<Typography variant="h6" color="text.secondary" gutterBottom>
						{modules.length === 0 
							? 'No modules available' 
							: 'No modules match your filters'}
					</Typography>
					{modules.length === 0 && (
						<Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
							Make sure modules are properly discovered in the backend.
						</Typography>
					)}
					{modules.length > 0 && (
						<Button
							variant="outlined"
							onClick={() => {
								setSearchTerm('');
								setCategoryFilter('all');
								setStateFilter('all');
							}}
							sx={{ mt: 2 }}
						>
							Clear Filters
						</Button>
					)}
				</Paper>
			) : (
				<Grid container spacing={3}>
					{filteredModules.map((module) => (
						<Grid item xs={12} sm={6} md={4} lg={3} key={module.name}>
							<Card
								sx={{
									height: '100%',
									display: 'flex',
									flexDirection: 'column',
									position: 'relative',
								}}
							>
								<CardContent sx={{ flexGrow: 1 }}>
									<Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'start', mb: 1 }}>
										<Typography variant="h6" component="h2" sx={{ fontWeight: 'bold' }}>
											{module.name}
										</Typography>
										<Chip
											label={getStateLabel(module.state, module.installed)}
											color={getStateColor(module.state, module.installed) as any}
											size="small"
										/>
									</Box>

									{module.category && (
										<Chip
											icon={<CategoryIcon />}
											label={module.category}
											size="small"
											variant="outlined"
											sx={{ mb: 1 }}
										/>
									)}

									<Typography variant="body2" color="text.secondary" sx={{ mb: 2, minHeight: 60 }}>
										{module.description || 'No description available'}
									</Typography>

									<Box sx={{ mb: 2 }}>
										<Typography variant="caption" color="text.secondary">
											Version: {module.version}
										</Typography>
										{module.author && (
											<Typography variant="caption" color="text.secondary" display="block">
												Author: {module.author}
											</Typography>
										)}
									</Box>

									{module.depends && module.depends.length > 0 && (
										<Box sx={{ mb: 2 }}>
											<Typography variant="caption" color="text.secondary" display="block">
												Depends on: {module.depends.join(', ')}
											</Typography>
										</Box>
									)}

									{module.dependents && module.dependents.length > 0 && (
										<Alert severity="info" sx={{ mb: 2 }}>
											Required by: {module.dependents.join(', ')}
										</Alert>
									)}
								</CardContent>

								<Box sx={{ p: 2, pt: 0, display: 'flex', gap: 1 }}>
									{!module.installed ? (
										<Button
											variant="contained"
											color="primary"
											fullWidth
											startIcon={<InstallIcon />}
											onClick={() => handleInstall(module)}
										>
											Install
										</Button>
									) : (
										<Button
											variant="outlined"
											color="error"
											fullWidth
											startIcon={<UninstallIcon />}
											onClick={() => handleUninstall(module)}
											disabled={!module.can_uninstall}
										>
											Uninstall
										</Button>
									)}
								</Box>
							</Card>
						</Grid>
					))}
				</Grid>
			)}

			{/* Action Confirmation Dialog */}
			<Dialog
				open={actionDialog.open}
				onClose={() => !actionLoading && setActionDialog({ open: false, module: null, action: null })}
			>
				<DialogTitle>
					{actionDialog.action === 'install' ? 'Install Module' : 'Uninstall Module'}
				</DialogTitle>
				<DialogContent>
					<DialogContentText>
						{actionDialog.action === 'install' ? (
							<>
								Are you sure you want to install <strong>{actionDialog.module?.name}</strong>?
								{actionDialog.module?.depends && actionDialog.module.depends.length > 0 && (
									<>
										<br />
										<br />
										This will also install dependencies: {actionDialog.module.depends.join(', ')}
									</>
								)}
							</>
						) : (
							<>
								Are you sure you want to uninstall <strong>{actionDialog.module?.name}</strong>?
								<br />
								<br />
								This will remove all data associated with this module, including database tables.
								{actionDialog.module?.dependents && actionDialog.module.dependents.length > 0 && (
									<>
										<br />
										<br />
										<Alert severity="warning">
											This module is required by: {actionDialog.module.dependents.join(', ')}
											<br />
											You cannot uninstall it until those modules are uninstalled first.
										</Alert>
									</>
								)}
							</>
						)}
					</DialogContentText>
				</DialogContent>
				<DialogActions>
					<Button
						onClick={() => setActionDialog({ open: false, module: null, action: null })}
						disabled={actionLoading}
					>
						Cancel
					</Button>
					<Button
						onClick={confirmAction}
						variant="contained"
						color={actionDialog.action === 'install' ? 'primary' : 'error'}
						disabled={actionLoading || (actionDialog.action === 'uninstall' && !actionDialog.module?.can_uninstall)}
					>
						{actionLoading ? <CircularProgress size={20} /> : actionDialog.action === 'install' ? 'Install' : 'Uninstall'}
					</Button>
				</DialogActions>
			</Dialog>
		</Container>
	);
};

export default Apps;

