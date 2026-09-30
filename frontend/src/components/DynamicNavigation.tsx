import React, { useState, useEffect } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import { useDispatch, useSelector } from 'react-redux';
import {
  Drawer,
  List,
  ListItem,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Toolbar,
  Divider,
  Box,
  Typography,
  IconButton,
  Tooltip,
  useMediaQuery,
  useTheme,
  Collapse,
  CircularProgress,
  Avatar,
  Menu,
  MenuItem as MuiMenuItem,
} from '@mui/material';
import {
  People as PeopleIcon,
  Business as BusinessIcon,
  Person as PersonIcon,
  Security as SecurityIcon,
  Menu as MenuIcon,
  Settings as SettingsIcon,
  Inventory as InventoryIcon,
  Apps as AppsIcon,
  Folder as FolderIcon,
  ExpandLess,
  ExpandMore,
  Logout as LogoutIcon,
  Tune as TuneIcon,
  FormatListNumbered as SequenceIcon,
  Schedule as ScheduleIcon,
  Description as ReportIcon,
  AdminPanelSettings as AdminIcon,
  ChevronLeft as ChevronLeftIcon,
  ChevronRight as ChevronRightIcon,
  Search as SearchIcon,
  Star as StarIcon,
  History as HistoryIcon,
} from '@mui/icons-material';
import { AppDispatch, RootState } from '../store/store';
import { logout } from '../store/slices/authSlice';
import { toggleSidebar } from '../store/slices/uiSlice';
import apiClient, { MenuItem } from '../services/api';
import ThemeToggle from './ThemeToggle';
import GlobalSearch from './GlobalSearch';
import RecentRecords from './RecentRecords';
import FavoritesList from './FavoritesList';

const DRAWER_WIDTH = 240;
const COLLAPSED_DRAWER_WIDTH = 64;

// Icon mapping - maps common menu names to icons
const iconMap: { [key: string]: React.ReactNode } = {
  'Partners': <PeopleIcon />,
  'Products': <InventoryIcon />,
  'Apps': <AppsIcon />,
  'Settings': <SettingsIcon />,
  'Organisations': <BusinessIcon />,
  'Users': <PersonIcon />,
  'Groups': <PeopleIcon />,
  'Access Rights': <SecurityIcon />,
  'Field Access Rights': <SecurityIcon />,
  'Record Rules': <SecurityIcon />,
  // Technical administration
  'Technical': <AdminIcon />,
  'System Parameters': <TuneIcon />,
  'Sequences': <SequenceIcon />,
  'Scheduled Actions': <ScheduleIcon />,
  'Cron Jobs': <ScheduleIcon />,
  'Reports': <ReportIcon />,
  'Report Actions': <ReportIcon />,
};

// Get icon for menu item
const getIconForMenu = (name: string): React.ReactNode => {
  return iconMap[name] || <FolderIcon />;
};

export interface NavigationProps {
  open?: boolean;
  onClose?: () => void;
  variant?: 'permanent' | 'persistent' | 'temporary';
  collapsed?: boolean;
  onToggleCollapse?: () => void;
}

const DynamicNavigation: React.FC<NavigationProps> = ({
  open: controlledOpen,
  onClose,
  variant = 'permanent',
  collapsed: controlledCollapsed,
  onToggleCollapse,
}) => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const location = useLocation();
  const theme = useTheme();
  const isMobile = useMediaQuery(theme.breakpoints.down('sm'));
  const { user } = useSelector((state: RootState) => state.auth);
  const sidebarOpen = useSelector((state: RootState) => state.ui?.sidebarOpen ?? true);

  const isCollapsed =
    controlledCollapsed !== undefined ? controlledCollapsed : !sidebarOpen;

  const [mobileOpen, setMobileOpen] = useState(false);
  const [expandedMenus, setExpandedMenus] = useState<{ [key: number]: boolean }>({});
  const [menus, setMenus] = useState<MenuItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [userMenuAnchor, setUserMenuAnchor] = useState<null | HTMLElement>(null);

  const handleToggleSidebar = () => {
    if (onToggleCollapse) {
      onToggleCollapse();
    } else {
      dispatch(toggleSidebar());
    }
  };

  // Load menus from API
  useEffect(() => {
    const loadMenus = async () => {
      try {
        setLoading(true);
        setError(null);
        const response = await apiClient.getMenus();
        setMenus(response.menus || []);
      } catch (err: any) {
        const errorMessage = err?.message || '';
        // Fetch failures can occur transiently while auth/navigation swaps
        // pages; the empty-menu fallback is sufficient and avoids noisy
        // browser-console errors for a recoverable request race.
        if (errorMessage && errorMessage !== 'Failed to fetch' && err?.response) {
          console.error('Failed to load menus:', err);
        }
        setError(err.message || 'Failed to load menus');
        setMenus([]);
      } finally {
        setLoading(false);
      }
    };

    loadMenus();
  }, []);

  // Initialize expanded menus based on current location
  useEffect(() => {
    if (menus.length === 0) return;

    const checkMenuActive = (menu: MenuItem): boolean => {
      if (menu.action?.res_model) {
        const modelPath = `/${menu.action.res_model.replace('.', '/')}`;
        if (location.pathname.includes(modelPath)) {
          return true;
        }
      }
      if (menu.children) {
        return menu.children.some(checkMenuActive);
      }
      return false;
    };

    setExpandedMenus((prevExpanded) => {
      const newExpanded: { [key: number]: boolean } = { ...prevExpanded };
      menus.forEach((menu) => {
        if (menu.children && menu.children.length > 0) {
          const hasActive = checkMenuActive(menu);
          if (hasActive) {
            newExpanded[menu.id] = true;
          }
        }
      });
      return newExpanded;
    });
  }, [location.pathname, menus]);

  const handleMenuClick = async (menu: MenuItem) => {
    if (menu.children && menu.children.length > 0) {
      if (isCollapsed && !isMobile) {
        handleToggleSidebar();
        setExpandedMenus((prev) => ({
          ...prev,
          [menu.id]: true,
        }));
        return;
      }
      // Toggle submenu
      setExpandedMenus((prev) => ({
        ...prev,
        [menu.id]: !prev[menu.id],
      }));
      return;
    }

    // Special handling for menus without actions (like Apps)
    if (!menu.action_id && !menu.action) {
      const specialRoutes: { [key: string]: string } = {
        'Apps': '/apps',
        'Home': '/',
        'System Parameters': '/system-parameters',
        'Sequences': '/sequences',
        'Scheduled Actions': '/cron-jobs',
        'Cron Jobs': '/cron-jobs',
        'Reports': '/reports',
        'Report Actions': '/reports',
      };
      const route = specialRoutes[menu.name];
      if (route) {
        navigate(route);
        if (isMobile) setMobileOpen(false);
        return;
      }
    }

    // Execute action
    if (menu.action_id && menu.action_type) {
      try {
        const action = await apiClient.executeAction(menu.action_type, menu.action_id);
        handleActionExecution(action);
      } catch (err: any) {
        console.error('Failed to execute action:', err);
        if (menu.action) {
          handleActionExecution(menu.action);
        }
      }
    } else if (menu.action) {
      handleActionExecution(menu.action);
    }
  };

  const handleActionExecution = (action: any) => {
    if (isMobile) setMobileOpen(false);

    if (action.res_model) {
      const specialModelRoutes: { [key: string]: string } = {
        'ir.module.module': '/apps',
      };
      const specialRoute = specialModelRoutes[action.res_model];
      if (specialRoute) {
        navigate(specialRoute);
        return;
      }

      const modelPath = action.res_model.replace(/\./g, '/');

      let parsedDomain: any[] = [];
      if (action.domain && typeof action.domain === 'string') {
        try {
          parsedDomain = JSON.parse(action.domain);
        } catch (e) {
          console.warn('Failed to parse action domain:', action.domain);
        }
      } else if (Array.isArray(action.domain)) {
        parsedDomain = action.domain;
      }

      navigate(`/${modelPath}`, {
        state: {
          actionId: action.id,
          domain: parsedDomain,
          viewMode: action.view_mode,
          limit: action.limit,
          actionName: action.name,
        },
      });
    } else if (action.url) {
      if (action.target === 'new') {
        window.open(action.url, '_blank');
      } else {
        window.location.href = action.url;
      }
    } else if (action.model_name || action.model_id) {
      console.warn('Server actions not yet implemented');
    }
  };

  const isMenuItemActive = (menu: MenuItem): boolean => {
    if (menu.action?.res_model) {
      const modelPath = `/${menu.action.res_model.replace('.', '/')}`;
      return location.pathname.includes(modelPath);
    }
    if (menu.name === 'Apps' && location.pathname === '/apps') return true;
    if (menu.name === 'Home' && location.pathname === '/') return true;
    return false;
  };

  const renderMenuItems = (items: MenuItem[], level: number = 0) => {
    return items.map((item) => {
      const hasChildren = item.children && item.children.length > 0;
      const isExpanded = expandedMenus[item.id] || false;
      const isActive = isMenuItemActive(item);

      const menuButton = (
        <ListItemButton
          onClick={() => handleMenuClick(item)}
          selected={isActive}
          sx={{
            minHeight: 48,
            justifyContent: isCollapsed && !isMobile ? 'center' : 'initial',
            px: isCollapsed && !isMobile ? 2.5 : 2,
            mx: 1,
            borderRadius: 1,
            color: isActive ? '#90caf9' : 'rgba(255, 255, 255, 0.85)',
            '&.Mui-selected': {
              backgroundColor: 'rgba(144, 202, 249, 0.16)',
              color: '#90caf9',
              '&:hover': {
                backgroundColor: 'rgba(144, 202, 249, 0.24)',
              },
            },
            '&:hover': {
              backgroundColor: 'rgba(255, 255, 255, 0.08)',
              color: '#ffffff',
            },
          }}
        >
          <ListItemIcon
            sx={{
              minWidth: 0,
              mr: isCollapsed && !isMobile ? 0 : 2,
              justifyContent: 'center',
              color: isActive ? '#90caf9' : 'rgba(255, 255, 255, 0.7)',
            }}
          >
            {getIconForMenu(item.name)}
          </ListItemIcon>
          {(!isCollapsed || isMobile) && (
            <>
              <ListItemText
                primary={item.name}
                primaryTypographyProps={{
                  fontSize: '0.9rem',
                  fontWeight: isActive ? 600 : 400,
                }}
              />
              {hasChildren &&
                (isExpanded ? (
                  <ExpandLess sx={{ color: 'rgba(255, 255, 255, 0.7)' }} />
                ) : (
                  <ExpandMore sx={{ color: 'rgba(255, 255, 255, 0.7)' }} />
                ))}
            </>
          )}
        </ListItemButton>
      );

      return (
        <React.Fragment key={item.id}>
          <ListItem disablePadding sx={{ display: 'block', mb: 0.5, pl: level * (isCollapsed && !isMobile ? 0 : 1) }}>
            {isCollapsed && !isMobile ? (
              <Tooltip title={item.name} placement="right">
                {menuButton}
              </Tooltip>
            ) : (
              menuButton
            )}
          </ListItem>
          {hasChildren && (!isCollapsed || isMobile) && (
            <Collapse in={isExpanded} timeout="auto" unmountOnExit>
              <List
                component="div"
                disablePadding
                sx={{ backgroundColor: 'rgba(0, 0, 0, 0.15)', py: 0.5 }}
              >
                {renderMenuItems(item.children!, level + 1)}
              </List>
            </Collapse>
          )}
        </React.Fragment>
      );
    });
  };

  const open = controlledOpen !== undefined ? controlledOpen : isMobile ? mobileOpen : true;

  const handleUserMenuOpen = (event: React.MouseEvent<HTMLElement>) => {
    setUserMenuAnchor(event.currentTarget);
  };

  const handleUserMenuClose = () => {
    setUserMenuAnchor(null);
  };

  const handleMyProfile = () => {
    handleUserMenuClose();
    if (user?.id) {
      navigate(`/users/${user.id}/edit`);
    }
  };

  const handleLogout = async () => {
    handleUserMenuClose();
    await dispatch(logout());
    navigate('/login');
  };

  const currentWidth = isCollapsed && !isMobile ? COLLAPSED_DRAWER_WIDTH : DRAWER_WIDTH;

  const sidebarDarkStyles = {
    backgroundColor: '#1e1e2d',
    color: '#ffffff',
    borderRight: '1px solid rgba(255, 255, 255, 0.08)',
    overflowX: 'hidden',
    transition: theme.transitions.create('width', {
      easing: theme.transitions.easing.sharp,
      duration: theme.transitions.duration.enteringScreen,
    }),
  };

  const drawerContent = (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', color: '#ffffff' }}>
      <Toolbar
        sx={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: isCollapsed && !isMobile ? 'center' : 'space-between',
          px: isCollapsed && !isMobile ? 1 : 2,
          minHeight: 64,
        }}
      >
        {(!isCollapsed || isMobile) && (
          <Typography
            variant="h6"
            noWrap
            component="div"
            sx={{
              fontWeight: 700,
              letterSpacing: 1,
              color: '#ffffff',
              display: 'flex',
              alignItems: 'center',
            }}
          >
            godo
          </Typography>
        )}
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
          <ThemeToggle />
          {!isMobile && (
            <Tooltip title={isCollapsed ? 'Expand sidebar' : 'Collapse sidebar'}>
              <IconButton
                onClick={handleToggleSidebar}
                aria-label={isCollapsed ? 'expand sidebar' : 'collapse sidebar'}
                sx={{
                  color: 'rgba(255, 255, 255, 0.7)',
                  '&:hover': { color: '#ffffff', backgroundColor: 'rgba(255, 255, 255, 0.08)' },
                }}
                size="small"
              >
                {isCollapsed ? <ChevronRightIcon /> : <ChevronLeftIcon />}
              </IconButton>
            </Tooltip>
          )}
          {isMobile && (
            <IconButton
              onClick={() => setMobileOpen(false)}
              sx={{ color: 'rgba(255, 255, 255, 0.7)' }}
            >
              <MenuIcon />
            </IconButton>
          )}
        </Box>
      </Toolbar>
      <Divider sx={{ borderColor: 'rgba(255, 255, 255, 0.08)' }} />

      {/* Global Search */}
      {(!isCollapsed || isMobile) ? (
        <>
          <Box sx={{ p: 1 }}>
            <GlobalSearch placeholder="Search..." />
          </Box>
          <Divider sx={{ borderColor: 'rgba(255, 255, 255, 0.08)' }} />
        </>
      ) : (
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 1 }}>
          <Tooltip title="Search..." placement="right">
            <IconButton
              onClick={handleToggleSidebar}
              sx={{ color: 'rgba(255, 255, 255, 0.7)', '&:hover': { color: '#ffffff' } }}
            >
              <SearchIcon />
            </IconButton>
          </Tooltip>
        </Box>
      )}

      {/* Menu items */}
      <Box sx={{ flexGrow: 1, overflowY: 'auto', overflowX: 'hidden', pt: 1 }}>
        {loading ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', p: 3 }}>
            <CircularProgress size={24} sx={{ color: '#90caf9' }} />
          </Box>
        ) : error ? (
          <Box sx={{ p: 2 }}>
            <Typography variant="caption" color="error">
              {error}
            </Typography>
          </Box>
        ) : menus.length === 0 ? (
          <Box sx={{ p: 2 }}>
            <Typography variant="body2" sx={{ color: 'rgba(255, 255, 255, 0.5)' }}>
              No menus available
            </Typography>
          </Box>
        ) : (
          <List disablePadding>{renderMenuItems(menus)}</List>
        )}
      </Box>

      {/* Favorites section */}
      {(!isCollapsed || isMobile) ? (
        <>
          <Divider sx={{ borderColor: 'rgba(255, 255, 255, 0.08)' }} />
          <FavoritesList maxItems={10} collapsible defaultExpanded={false} />
        </>
      ) : (
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 0.5 }}>
          <Tooltip title="Favorites" placement="right">
            <IconButton
              onClick={handleToggleSidebar}
              sx={{ color: 'rgba(255, 255, 255, 0.7)' }}
              size="small"
            >
              <StarIcon fontSize="small" />
            </IconButton>
          </Tooltip>
        </Box>
      )}

      {/* Recent Records section */}
      {(!isCollapsed || isMobile) ? (
        <>
          <Divider sx={{ borderColor: 'rgba(255, 255, 255, 0.08)' }} />
          <RecentRecords maxItems={5} collapsible defaultExpanded={false} />
        </>
      ) : (
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 0.5 }}>
          <Tooltip title="Recent Records" placement="right">
            <IconButton
              onClick={handleToggleSidebar}
              sx={{ color: 'rgba(255, 255, 255, 0.7)' }}
              size="small"
            >
              <HistoryIcon fontSize="small" />
            </IconButton>
          </Tooltip>
        </Box>
      )}

      {/* User menu section - always at bottom */}
      <Divider sx={{ borderColor: 'rgba(255, 255, 255, 0.08)' }} />
      <Box sx={{ p: isCollapsed && !isMobile ? 1 : 1, display: 'flex', justifyContent: 'center' }}>
        <ListItemButton
          onClick={handleUserMenuOpen}
          sx={{
            borderRadius: 1,
            px: isCollapsed && !isMobile ? 1 : 1.5,
            justifyContent: isCollapsed && !isMobile ? 'center' : 'initial',
            width: '100%',
            '&:hover': {
              backgroundColor: 'rgba(255, 255, 255, 0.08)',
            },
          }}
        >
          <ListItemIcon
            sx={{
              minWidth: 0,
              mr: isCollapsed && !isMobile ? 0 : 1.5,
              justifyContent: 'center',
            }}
          >
            <Avatar
              sx={{
                width: 32,
                height: 32,
                bgcolor: '#1976d2',
                color: '#ffffff',
                fontSize: '0.875rem',
                fontWeight: 600,
              }}
            >
              {user?.name?.[0]?.toUpperCase() || 'U'}
            </Avatar>
          </ListItemIcon>
          {(!isCollapsed || isMobile) && (
            <ListItemText
              primary={user?.name || 'User'}
              secondary={user?.email || user?.login}
              primaryTypographyProps={{
                noWrap: true,
                fontSize: '0.875rem',
                fontWeight: 500,
                color: '#ffffff',
              }}
              secondaryTypographyProps={{
                noWrap: true,
                variant: 'caption',
                sx: { color: 'rgba(255, 255, 255, 0.6)' },
              }}
            />
          )}
        </ListItemButton>
      </Box>

      <Menu
        anchorEl={userMenuAnchor}
        open={Boolean(userMenuAnchor)}
        onClose={handleUserMenuClose}
        anchorOrigin={{
          vertical: 'top',
          horizontal: 'right',
        }}
        transformOrigin={{
          vertical: 'bottom',
          horizontal: 'left',
        }}
        PaperProps={{
          sx: {
            minWidth: 180,
            bgcolor: '#252538',
            color: '#ffffff',
            boxShadow: 4,
            '& .MuiMenuItem-root': {
              fontSize: '0.875rem',
              '&:hover': {
                bgcolor: 'rgba(255, 255, 255, 0.08)',
              },
            },
          },
        }}
      >
        <MuiMenuItem disabled sx={{ opacity: '0.85 !important' }}>
          <ListItemIcon sx={{ color: 'rgba(255, 255, 255, 0.7)' }}>
            <PersonIcon fontSize="small" />
          </ListItemIcon>
          <Typography variant="body2" sx={{ color: '#ffffff', fontWeight: 600 }}>
            {user?.name || 'User'}
          </Typography>
        </MuiMenuItem>
        <MuiMenuItem disabled sx={{ opacity: '0.7 !important', pt: 0 }}>
          <Typography variant="caption" sx={{ color: 'rgba(255, 255, 255, 0.6)', pl: 4.5 }}>
            {user?.email || user?.login}
          </Typography>
        </MuiMenuItem>
        <Divider sx={{ borderColor: 'rgba(255, 255, 255, 0.08)' }} />
        <MuiMenuItem onClick={handleMyProfile}>
          <ListItemIcon sx={{ color: 'rgba(255, 255, 255, 0.7)' }}>
            <SettingsIcon fontSize="small" />
          </ListItemIcon>
          My Profile
        </MuiMenuItem>
        <MuiMenuItem onClick={handleLogout}>
          <ListItemIcon sx={{ color: '#f48fb1' }}>
            <LogoutIcon fontSize="small" />
          </ListItemIcon>
          <Typography variant="body2" sx={{ color: '#f48fb1' }}>
            Logout
          </Typography>
        </MuiMenuItem>
      </Menu>
    </Box>
  );

  if (variant === 'temporary') {
    return (
      <Drawer
        variant="temporary"
        open={open}
        onClose={onClose || (() => setMobileOpen(false))}
        ModalProps={{
          keepMounted: true,
        }}
        sx={{
          width: DRAWER_WIDTH,
          flexShrink: 0,
          '& .MuiDrawer-paper': {
            width: DRAWER_WIDTH,
            boxSizing: 'border-box',
            ...sidebarDarkStyles,
          },
        }}
      >
        {drawerContent}
      </Drawer>
    );
  }

  if (variant === 'persistent') {
    return (
      <Drawer
        variant="persistent"
        open={open}
        sx={{
          width: currentWidth,
          flexShrink: 0,
          '& .MuiDrawer-paper': {
            width: currentWidth,
            boxSizing: 'border-box',
            ...sidebarDarkStyles,
          },
        }}
      >
        {drawerContent}
      </Drawer>
    );
  }

  // Permanent drawer - responsive: temporary on mobile, permanent on desktop
  if (isMobile) {
    return (
      <>
        {/* Mobile menu button */}
        <IconButton
          color="inherit"
          aria-label="open drawer"
          edge="start"
          onClick={() => setMobileOpen(true)}
          sx={{
            position: 'fixed',
            top: 8,
            left: 8,
            zIndex: theme.zIndex.drawer + 1,
            bgcolor: '#1e1e2d',
            color: '#ffffff',
            boxShadow: 1,
            '&:hover': {
              bgcolor: '#2a2a3c',
            },
          }}
        >
          <MenuIcon />
        </IconButton>
        <Drawer
          variant="temporary"
          open={mobileOpen}
          onClose={() => setMobileOpen(false)}
          ModalProps={{
            keepMounted: true,
          }}
          sx={{
            display: { xs: 'block', sm: 'none' },
            '& .MuiDrawer-paper': {
              width: DRAWER_WIDTH,
              boxSizing: 'border-box',
              ...sidebarDarkStyles,
            },
          }}
        >
          {drawerContent}
        </Drawer>
      </>
    );
  }

  return (
    <Drawer
      variant="permanent"
      sx={{
        width: currentWidth,
        flexShrink: 0,
        whiteSpace: 'nowrap',
        display: { xs: 'none', sm: 'block' },
        '& .MuiDrawer-paper': {
          width: currentWidth,
          boxSizing: 'border-box',
          ...sidebarDarkStyles,
        },
      }}
      open
    >
      {drawerContent}
    </Drawer>
  );
};

export default DynamicNavigation;
