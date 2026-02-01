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
} from '@mui/icons-material';
import { AppDispatch, RootState } from '../store/store';
import { logout } from '../store/slices/authSlice';
import apiClient, { MenuItem } from '../services/api';
import ThemeToggle from './ThemeToggle';
import GlobalSearch from './GlobalSearch';
import RecentRecords from './RecentRecords';
import FavoritesList from './FavoritesList';

const drawerWidth = 240;

// Icon mapping - maps common menu names to icons
const iconMap: { [key: string]: React.ReactNode } = {
  'Partners': <PeopleIcon />,
  'Products': <InventoryIcon />,
  'Apps': <AppsIcon />,
  'Settings': <SettingsIcon />,
  'Companies': <BusinessIcon />,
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

interface NavigationProps {
  open?: boolean;
  onClose?: () => void;
  variant?: 'permanent' | 'persistent' | 'temporary';
}

const DynamicNavigation: React.FC<NavigationProps> = ({
  open: controlledOpen,
  onClose,
  variant = 'permanent',
}) => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const location = useLocation();
  const theme = useTheme();
  const isMobile = useMediaQuery(theme.breakpoints.down('sm'));
  const { user } = useSelector((state: RootState) => state.auth);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [expandedMenus, setExpandedMenus] = useState<{ [key: number]: boolean }>({});
  const [menus, setMenus] = useState<MenuItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [userMenuAnchor, setUserMenuAnchor] = useState<null | HTMLElement>(null);

  // Load menus from API
  useEffect(() => {
    const loadMenus = async () => {
      try {
        setLoading(true);
        setError(null);
        const response = await apiClient.getMenus();
        setMenus(response.menus || []);
      } catch (err: any) {
        console.error('Failed to load menus:', err);
        setError(err.message || 'Failed to load menus');
        // Fallback to empty menu - user will see empty navigation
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
      // Check if this menu or any child is active
      if (menu.action?.res_model) {
        // Simple check - could be enhanced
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
      // Toggle submenu
      setExpandedMenus((prev) => ({
        ...prev,
        [menu.id]: !prev[menu.id],
      }));
      return;
    }

    // Special handling for menus without actions (like Apps)
    if (!menu.action_id && !menu.action) {
      // Navigate based on menu name for known special pages
      const specialRoutes: { [key: string]: string } = {
        'Apps': '/apps',
        'Home': '/',
        // Technical administration pages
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
        // Try to navigate based on action in menu object if available
        if (menu.action) {
          handleActionExecution(menu.action);
        }
      }
    } else if (menu.action) {
      // Action already loaded in menu object
      handleActionExecution(menu.action);
    }
  };

  const handleActionExecution = (action: any) => {
    // Window action - has res_model field
    if (action.res_model) {
      // Special handling for certain models that have dedicated pages
      const specialModelRoutes: { [key: string]: string } = {
        'ir.module.module': '/apps',
      };
      const specialRoute = specialModelRoutes[action.res_model];
      if (specialRoute) {
        navigate(specialRoute);
        return;
      }
      // Navigate to model list view with action context
      const modelPath = action.res_model.replace(/\./g, '/');

      // Parse domain string to array (backend stores domain as JSON string)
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
      // URL action - has url field
      if (action.target === 'new') {
        window.open(action.url, '_blank');
      } else {
        window.location.href = action.url;
      }
    } else if (action.model_name || action.model_id) {
      // Server action - has model_name or model_id
      console.warn('Server actions not yet implemented');
    }
  };

  const renderMenuItems = (items: MenuItem[], level: number = 0) => {
    return items.map((item) => {
      const hasChildren = item.children && item.children.length > 0;
      const isExpanded = expandedMenus[item.id] || false;
      const isActive = false; // Could be enhanced to check if current route matches

      return (
        <React.Fragment key={item.id}>
          <ListItem disablePadding sx={{ pl: level * 2 }}>
            <ListItemButton
              onClick={() => handleMenuClick(item)}
              selected={isActive}
              sx={{
                minHeight: 48,
                '&.Mui-selected': {
                  backgroundColor: theme.palette.action.selected,
                },
              }}
            >
              <ListItemIcon sx={{ minWidth: 40 }}>
                {getIconForMenu(item.name)}
              </ListItemIcon>
              <ListItemText primary={item.name} />
              {hasChildren && (isExpanded ? <ExpandLess /> : <ExpandMore />)}
            </ListItemButton>
          </ListItem>
          {hasChildren && (
            <Collapse in={isExpanded} timeout="auto" unmountOnExit>
              <List component="div" disablePadding>
                {renderMenuItems(item.children!, level + 1)}
              </List>
            </Collapse>
          )}
        </React.Fragment>
      );
    });
  };

  // Use controlled open if provided, otherwise use mobile state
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

  const drawerContent = (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <Toolbar
        sx={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'flex-end',
          px: [1],
        }}
      >
        <ThemeToggle />
        {isMobile && (
          <IconButton onClick={() => setMobileOpen(false)}>
            <MenuIcon />
          </IconButton>
        )}
      </Toolbar>
      <Divider />
      {/* Global Search */}
      <Box sx={{ p: 1 }}>
        <GlobalSearch placeholder="Search..." />
      </Box>
      <Divider />
      <Box sx={{ flexGrow: 1, overflow: 'auto' }}>
        {loading ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', p: 3 }}>
            <CircularProgress size={24} />
          </Box>
        ) : error ? (
          <Box sx={{ p: 2 }}>
            <Typography variant="caption" color="error">
              {error}
            </Typography>
          </Box>
        ) : menus.length === 0 ? (
          <Box sx={{ p: 2 }}>
            <Typography variant="body2" color="text.secondary">
              No menus available
            </Typography>
          </Box>
        ) : (
          <List>{renderMenuItems(menus)}</List>
        )}
      </Box>
      {/* Favorites section */}
      <Divider />
      <FavoritesList maxItems={10} collapsible defaultExpanded={false} />
      {/* Recent Records section */}
      <Divider />
      <RecentRecords maxItems={5} collapsible defaultExpanded={false} />
      {/* User menu section - always at bottom */}
      <Divider />
      <Box sx={{ p: 1 }}>
        <ListItemButton
          onClick={handleUserMenuOpen}
          sx={{
            borderRadius: 1,
            '&:hover': {
              backgroundColor: theme.palette.action.hover,
            },
          }}
        >
          <ListItemIcon>
            <Avatar sx={{ width: 32, height: 32, bgcolor: theme.palette.primary.main }}>
              {user?.name?.[0]?.toUpperCase() || 'U'}
            </Avatar>
          </ListItemIcon>
          <ListItemText
            primary={user?.name || 'User'}
            secondary={user?.email || user?.login}
            primaryTypographyProps={{ noWrap: true }}
            secondaryTypographyProps={{ noWrap: true, variant: 'caption' }}
          />
        </ListItemButton>
      </Box>
      <Menu
        anchorEl={userMenuAnchor}
        open={Boolean(userMenuAnchor)}
        onClose={handleUserMenuClose}
        anchorOrigin={{
          vertical: 'top',
          horizontal: 'center',
        }}
        transformOrigin={{
          vertical: 'bottom',
          horizontal: 'center',
        }}
      >
        <MuiMenuItem disabled>
          <ListItemIcon>
            <PersonIcon fontSize="small" />
          </ListItemIcon>
          <Typography variant="body2">{user?.name || 'User'}</Typography>
        </MuiMenuItem>
        <MuiMenuItem disabled>
          <Typography variant="caption" color="text.secondary" sx={{ pl: 4.5 }}>
            {user?.email || user?.login}
          </Typography>
        </MuiMenuItem>
        <Divider />
        <MuiMenuItem onClick={handleMyProfile}>
          <ListItemIcon>
            <SettingsIcon fontSize="small" />
          </ListItemIcon>
          My Profile
        </MuiMenuItem>
        <MuiMenuItem onClick={handleLogout}>
          <ListItemIcon>
            <LogoutIcon fontSize="small" />
          </ListItemIcon>
          Logout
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
          keepMounted: true, // Better open performance on mobile
        }}
        sx={{
          width: drawerWidth,
          flexShrink: 0,
          '& .MuiDrawer-paper': {
            width: drawerWidth,
            boxSizing: 'border-box',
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
          width: drawerWidth,
          flexShrink: 0,
          '& .MuiDrawer-paper': {
            width: drawerWidth,
            boxSizing: 'border-box',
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
            bgcolor: 'background.paper',
            boxShadow: 1,
            '&:hover': {
              bgcolor: 'background.paper',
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
            keepMounted: true, // Better open performance on mobile
          }}
          sx={{
            display: { xs: 'block', sm: 'none' },
            '& .MuiDrawer-paper': {
              width: drawerWidth,
              boxSizing: 'border-box',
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
        width: drawerWidth,
        flexShrink: 0,
        display: { xs: 'none', sm: 'block' },
        '& .MuiDrawer-paper': {
          width: drawerWidth,
          boxSizing: 'border-box',
        },
      }}
      open
    >
      {drawerContent}
    </Drawer>
  );
};

export default DynamicNavigation;

