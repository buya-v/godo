import React, { useState, useEffect, useCallback } from 'react';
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
	Avatar,
	IconButton,
	Tooltip,
	alpha,
} from '@mui/material';
import {
	Apps as AppsIcon,
	InstallDesktop as InstallIcon,
	DeleteOutline as UninstallIcon,
	Search as SearchIcon,
	Refresh as RefreshIcon,
	CheckCircle as InstalledIcon,
	Extension as ModuleIcon,
	Inventory as InventoryIcon,
	ShoppingCart as SalesIcon,
	People as CRMIcon,
	AccountBalance as AccountingIcon,
	Assignment as ProjectIcon,
	Settings as SettingsIcon,
	OpenInNew as WebsiteIcon,
} from '@mui/icons-material';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import SuccessAlert from '../components/SuccessAlert';

interface Module {
	name: string;
	shortdesc?: string;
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

// Map module names to icons and colors
const moduleIconMap: { [key: string]: { icon: React.ReactNode; color: string } } = {
	base: { icon: <SettingsIcon />, color: '#7C3AED' },
	product: { icon: <InventoryIcon />, color: '#059669' },
	sales: { icon: <SalesIcon />, color: '#DC2626' },
	crm: { icon: <CRMIcon />, color: '#2563EB' },
	accounting: { icon: <AccountingIcon />, color: '#D97706' },
	inventory: { icon: <InventoryIcon />, color: '#0891B2' },
	project: { icon: <ProjectIcon />, color: '#7C3AED' },
};

const getModuleIcon = (moduleName: string) => {
	const config = moduleIconMap[moduleName.toLowerCase()];
	if (config) {
		return config;
	}
	return { icon: <ModuleIcon />, color: '#6B7280' };
};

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

	const loadModules = useCallback(async () => {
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
			if (
				errorMessage.includes('authentication required') ||
				errorMessage.includes('401') ||
				errorMessage.includes('403')
			) {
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
	}, []);

	const filterModules = useCallback(() => {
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
					mod.shortdesc?.toLowerCase().includes(term) ||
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
	}, [modules, searchTerm, categoryFilter, stateFilter]);

	useEffect(() => {
		// Wait a bit to ensure auth state is loaded
		const timer = setTimeout(() => {
			loadModules();
		}, 100);
		return () => clearTimeout(timer);
	}, [loadModules]);

	useEffect(() => {
		filterModules();
	}, [filterModules]);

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
				`Module ${actionDialog.action === 'install' ? 'installed' : 'uninstalled'} successfully. Refreshing...`
			);
			setActionDialog({ open: false, module: null, action: null });
			// Reload the page to refresh navigation menus
			setTimeout(() => {
				window.location.reload();
			}, 1500);
		} catch (err: any) {
			setError(err?.message || `Failed to ${actionDialog.action} module`);
		} finally {
			setActionLoading(false);
		}
	};

	const categories = Array.from(new Set(modules.map((m) => m.category).filter(Boolean)));

	const getDisplayName = (module: Module | null) => {
		if (!module) return '';
		return module.shortdesc || module.name.charAt(0).toUpperCase() + module.name.slice(1);
	};

	return (
		<Container maxWidth="xl" sx={{ mt: 4, mb: 4 }}>
			{/* Header */}
			<Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 4 }}>
				<Box>
					<Typography variant="h4" component="h1" sx={{ fontWeight: 600, display: 'flex', alignItems: 'center', gap: 1 }}>
						<AppsIcon sx={{ fontSize: 36 }} />
						Apps
					</Typography>
					<Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
						Install and manage your GODO applications
					</Typography>
				</Box>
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
			<Paper sx={{ p: 2, mb: 4, borderRadius: 2 }} elevation={0} variant="outlined">
				<Grid container spacing={2} alignItems="center">
					<Grid item xs={12} md={4}>
						<TextField
							fullWidth
							placeholder="Search apps..."
							value={searchTerm}
							onChange={(e) => setSearchTerm(e.target.value)}
							size="small"
							InputProps={{
								startAdornment: (
									<InputAdornment position="start">
										<SearchIcon color="action" />
									</InputAdornment>
								),
							}}
							sx={{
								'& .MuiOutlinedInput-root': {
									borderRadius: 2,
									bgcolor: 'background.default'
								}
							}}
						/>
					</Grid>
					<Grid item xs={12} md={4}>
						<FormControl fullWidth size="small">
							<InputLabel>Category</InputLabel>
							<Select
								value={categoryFilter}
								label="Category"
								onChange={(e) => setCategoryFilter(e.target.value)}
								sx={{ borderRadius: 2, bgcolor: 'background.default' }}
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
						<FormControl fullWidth size="small">
							<InputLabel>Status</InputLabel>
							<Select
								value={stateFilter}
								label="Status"
								onChange={(e) => setStateFilter(e.target.value)}
								sx={{ borderRadius: 2, bgcolor: 'background.default' }}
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
				<Box sx={{ display: 'flex', justifyContent: 'center', p: 8 }}>
					<CircularProgress size={48} />
				</Box>
			) : filteredModules.length === 0 ? (
				<Paper sx={{ p: 6, textAlign: 'center', borderRadius: 2 }} elevation={0} variant="outlined">
					<AppsIcon sx={{ fontSize: 64, color: 'text.disabled', mb: 2 }} />
					<Typography variant="h6" color="text.secondary" gutterBottom>
						{modules.length === 0 ? 'No apps available' : 'No apps match your filters'}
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
					{filteredModules.map((module) => {
						const { icon, color } = getModuleIcon(module.name);
						const isInstalled = module.installed;

						return (
							<Grid item xs={12} sm={6} md={4} lg={3} key={module.name}>
								<Card
									sx={{
										height: '100%',
										display: 'flex',
										flexDirection: 'column',
										position: 'relative',
										borderRadius: 3,
										transition: 'all 0.2s ease-in-out',
										border: isInstalled ? `2px solid ${alpha(color, 0.3)}` : '1px solid',
										borderColor: isInstalled ? undefined : 'divider',
										'&:hover': {
											transform: 'translateY(-4px)',
											boxShadow: 6,
											borderColor: color,
										},
									}}
									elevation={isInstalled ? 2 : 0}
								>
									{/* Installed Badge */}
									{isInstalled && (
										<Box
											sx={{
												position: 'absolute',
												top: 12,
												right: 12,
												zIndex: 1,
											}}
										>
											<Tooltip title="Installed">
												<InstalledIcon sx={{ color: 'success.main', fontSize: 24 }} />
											</Tooltip>
										</Box>
									)}

									{/* App Icon Header */}
									<Box
										sx={{
											pt: 3,
											pb: 2,
											display: 'flex',
											justifyContent: 'center',
											background: isInstalled
												? `linear-gradient(135deg, ${alpha(color, 0.1)} 0%, ${alpha(color, 0.05)} 100%)`
												: 'transparent',
										}}
									>
										<Avatar
											sx={{
												width: 72,
												height: 72,
												bgcolor: isInstalled ? color : alpha(color, 0.1),
												color: isInstalled ? 'white' : color,
												fontSize: 36,
												boxShadow: isInstalled ? 3 : 0,
											}}
										>
											{icon}
										</Avatar>
									</Box>

									<CardContent sx={{ flexGrow: 1, pt: 1 }}>
										{/* App Name */}
										<Typography
											variant="h6"
											component="h2"
											sx={{
												fontWeight: 600,
												textAlign: 'center',
												mb: 0.5,
											}}
										>
											{getDisplayName(module)}
										</Typography>

										{/* Category */}
										{module.category && (
											<Box sx={{ textAlign: 'center', mb: 1.5 }}>
												<Chip
													label={module.category}
													size="small"
													variant="outlined"
													sx={{
														fontSize: '0.7rem',
														height: 22,
														borderRadius: 1,
													}}
												/>
											</Box>
										)}

										{/* Description */}
										<Typography
											variant="body2"
											color="text.secondary"
											sx={{
												mb: 2,
												minHeight: 48,
												display: '-webkit-box',
												WebkitLineClamp: 2,
												WebkitBoxOrient: 'vertical',
												overflow: 'hidden',
												textAlign: 'center',
												lineHeight: 1.5,
											}}
										>
											{module.description || 'No description available'}
										</Typography>

										{/* Version and Author */}
										<Box sx={{ textAlign: 'center', mb: 1 }}>
											<Typography variant="caption" color="text.secondary">
												v{module.version}
												{module.author && ` • ${module.author}`}
											</Typography>
										</Box>

										{/* Dependencies */}
										{module.depends && module.depends.length > 0 && module.depends[0] !== '' && (
											<Box sx={{ textAlign: 'center' }}>
												<Typography variant="caption" color="text.secondary">
													Requires: {module.depends.filter(d => d).join(', ')}
												</Typography>
											</Box>
										)}

										{/* Required by warning */}
										{module.dependents && module.dependents.length > 0 && (
											<Alert severity="info" sx={{ mt: 2, py: 0.5, fontSize: '0.75rem' }}>
												Required by: {module.dependents.join(', ')}
											</Alert>
										)}
									</CardContent>

									{/* Action Buttons */}
									<Box sx={{ p: 2, pt: 0 }}>
										{!isInstalled ? (
											<Button
												variant="contained"
												fullWidth
												startIcon={<InstallIcon />}
												onClick={() => handleInstall(module)}
												sx={{
													borderRadius: 2,
													py: 1,
													bgcolor: color,
													'&:hover': {
														bgcolor: color,
														filter: 'brightness(0.9)',
													},
												}}
											>
												Install
											</Button>
										) : (
											<Box sx={{ display: 'flex', gap: 1 }}>
												{module.website && (
													<Tooltip title="Visit website">
														<IconButton
															size="small"
															onClick={() => window.open(module.website, '_blank')}
															sx={{ border: 1, borderColor: 'divider' }}
														>
															<WebsiteIcon fontSize="small" />
														</IconButton>
													</Tooltip>
												)}
												<Button
													variant="outlined"
													color="error"
													fullWidth
													size="small"
													startIcon={<UninstallIcon />}
													onClick={() => handleUninstall(module)}
													disabled={!module.can_uninstall}
													sx={{ borderRadius: 2 }}
												>
													Uninstall
												</Button>
											</Box>
										)}
									</Box>
								</Card>
							</Grid>
						);
					})}
				</Grid>
			)}

			{/* Action Confirmation Dialog */}
			{actionDialog.module && (
				<Dialog
					open={actionDialog.open}
					onClose={() => !actionLoading && setActionDialog({ open: false, module: null, action: null })}
					PaperProps={{ sx: { borderRadius: 3, minWidth: 400 } }}
				>
					<DialogTitle sx={{ pb: 1 }}>
						<Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
							{actionDialog.action === 'install' ? (
								<InstallIcon color="primary" />
							) : (
								<UninstallIcon color="error" />
							)}
							{actionDialog.action === 'install' ? 'Install App' : 'Uninstall App'}
						</Box>
					</DialogTitle>
					<DialogContent>
						<DialogContentText component="div">
							{actionDialog.action === 'install' ? (
								<>
									<Typography>
										Are you sure you want to install <strong>{getDisplayName(actionDialog.module)}</strong>?
									</Typography>
									{actionDialog.module.depends && actionDialog.module.depends.length > 0 && actionDialog.module.depends[0] !== '' && (
										<Alert severity="info" sx={{ mt: 2 }}>
											This will also install dependencies: {actionDialog.module.depends.filter(d => d).join(', ')}
										</Alert>
									)}
								</>
							) : (
								<>
									<Typography>
										Are you sure you want to uninstall <strong>{getDisplayName(actionDialog.module)}</strong>?
									</Typography>
									<Alert severity="warning" sx={{ mt: 2 }}>
										This will remove all data associated with this app, including database tables.
									</Alert>
									{actionDialog.module.dependents && actionDialog.module.dependents.length > 0 && (
										<Alert severity="error" sx={{ mt: 2 }}>
											This app is required by: {actionDialog.module.dependents.join(', ')}
											<br />
											You cannot uninstall it until those apps are uninstalled first.
										</Alert>
									)}
								</>
							)}
						</DialogContentText>
					</DialogContent>
					<DialogActions sx={{ p: 2.5, pt: 1 }}>
						<Button
							onClick={() => setActionDialog({ open: false, module: null, action: null })}
							disabled={actionLoading}
							sx={{ borderRadius: 2 }}
						>
							Cancel
						</Button>
						<Button
							onClick={confirmAction}
							variant="contained"
							color={actionDialog.action === 'install' ? 'primary' : 'error'}
							disabled={actionLoading || (actionDialog.action === 'uninstall' && !actionDialog.module.can_uninstall)}
							sx={{ borderRadius: 2, minWidth: 100 }}
						>
							{actionLoading ? (
								<CircularProgress size={20} color="inherit" />
							) : actionDialog.action === 'install' ? (
								'Install'
							) : (
								'Uninstall'
							)}
						</Button>
					</DialogActions>
				</Dialog>
			)}
		</Container>
	);
};

export default Apps;
