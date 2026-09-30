import React, { useState, useEffect } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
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
  ExpandLess,
  ExpandMore,
  ChevronLeft as ChevronLeftIcon,
  ChevronRight as ChevronRightIcon,
} from '@mui/icons-material';
import ThemeToggle from './ThemeToggle';

const DRAWER_WIDTH = 240;
const COLLAPSED_DRAWER_WIDTH = 64;

interface SubMenuItem {
  label: string;
  icon: React.ReactNode;
  path: string;
}

interface MenuItem {
  label: string;
  icon: React.ReactNode;
  path?: string;
  submenu?: SubMenuItem[];
}

const menuItems: MenuItem[] = [
  { label: 'Partners', icon: <PeopleIcon />, path: '/partners' },
  { label: 'Products', icon: <InventoryIcon />, path: '/products' },
  { label: 'Apps', icon: <AppsIcon />, path: '/apps' },
  {
    label: 'Settings',
    icon: <SettingsIcon />,
    submenu: [
      { label: 'Organisations', icon: <BusinessIcon />, path: '/companies' },
      { label: 'Users', icon: <PersonIcon />, path: '/users' },
      { label: 'Groups', icon: <PeopleIcon />, path: '/groups' },
      { label: 'Access Rights', icon: <SecurityIcon />, path: '/access-rights' },
      { label: 'Field Access Rights', icon: <SecurityIcon />, path: '/field-access-rights' },
      { label: 'Record Rules', icon: <SecurityIcon />, path: '/record-rules' },
    ],
  },
];

export interface NavigationProps {
  open?: boolean;
  onClose?: () => void;
  variant?: 'permanent' | 'persistent' | 'temporary';
  collapsed?: boolean;
  onToggleCollapse?: () => void;
}

const Navigation: React.FC<NavigationProps> = ({
  open: controlledOpen,
  onClose,
  variant = 'permanent',
  collapsed: controlledCollapsed,
  onToggleCollapse,
}) => {
  const navigate = useNavigate();
  const location = useLocation();
  const theme = useTheme();
  const isMobile = useMediaQuery(theme.breakpoints.down('sm'));
  const [mobileOpen, setMobileOpen] = useState(false);
  const [expandedMenus, setExpandedMenus] = useState<{ [key: string]: boolean }>({});
  const [internalCollapsed, setInternalCollapsed] = useState(false);

  const isCollapsed = controlledCollapsed !== undefined ? controlledCollapsed : internalCollapsed;

  const handleToggleCollapse = () => {
    if (onToggleCollapse) {
      onToggleCollapse();
    } else {
      setInternalCollapsed((prev) => !prev);
    }
  };

  const isNavItemActive = (path: string): boolean => {
    if (path === '/') {
      return location.pathname === '/';
    }
    return location.pathname === path || location.pathname.startsWith(`${path}/`);
  };

  const open = controlledOpen !== undefined ? controlledOpen : isMobile ? mobileOpen : true;

  // Initialize expanded menus based on current location
  useEffect(() => {
    setExpandedMenus((prevExpanded) => {
      const newExpandedMenus: { [key: string]: boolean } = { ...prevExpanded };
      menuItems.forEach((item) => {
        if (item.submenu) {
          const hasActiveSubmenu = item.submenu.some((subItem) => isNavItemActive(subItem.path));
          if (hasActiveSubmenu) {
            newExpandedMenus[item.label] = true;
          }
        }
      });
      return newExpandedMenus;
    });
  }, [location.pathname]);

  const handleDrawerToggle = () => {
    if (isMobile) {
      setMobileOpen(!mobileOpen);
    }
  };

  const handleNavigation = (path: string) => {
    navigate(path);
    if (isMobile) {
      setMobileOpen(false);
    }
    if (variant !== 'permanent' && onClose) {
      onClose();
    }
  };

  const handleMenuToggle = (label: string) => {
    if (isCollapsed && !isMobile) {
      handleToggleCollapse();
      setExpandedMenus((prev) => ({
        ...prev,
        [label]: true,
      }));
      return;
    }
    setExpandedMenus((prev) => ({
      ...prev,
      [label]: !prev[label],
    }));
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
                onClick={handleToggleCollapse}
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
        </Box>
      </Toolbar>
      <Divider sx={{ borderColor: 'rgba(255, 255, 255, 0.08)' }} />
      <List sx={{ flexGrow: 1, pt: 1 }}>
        {menuItems.map((item) => {
          if (item.submenu) {
            const isExpanded = expandedMenus[item.label] || false;
            const hasActiveSubmenu = item.submenu.some((subItem) => isNavItemActive(subItem.path));

            const menuButton = (
              <ListItemButton
                onClick={(e) => {
                  e.stopPropagation();
                  handleMenuToggle(item.label);
                }}
                sx={{
                  minHeight: 48,
                  justifyContent: isCollapsed && !isMobile ? 'center' : 'initial',
                  px: isCollapsed && !isMobile ? 2.5 : 2,
                  mx: 1,
                  borderRadius: 1,
                  color: 'rgba(255, 255, 255, 0.85)',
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
                    color: hasActiveSubmenu ? '#90caf9' : 'rgba(255, 255, 255, 0.7)',
                  }}
                >
                  {item.icon}
                </ListItemIcon>
                {(!isCollapsed || isMobile) && (
                  <>
                    <ListItemText
                      primary={item.label}
                      primaryTypographyProps={{
                        fontSize: '0.9rem',
                        fontWeight: hasActiveSubmenu ? 600 : 400,
                        color: hasActiveSubmenu ? '#90caf9' : 'inherit',
                      }}
                    />
                    {isExpanded ? (
                      <ExpandLess sx={{ color: 'rgba(255, 255, 255, 0.7)' }} />
                    ) : (
                      <ExpandMore sx={{ color: 'rgba(255, 255, 255, 0.7)' }} />
                    )}
                  </>
                )}
              </ListItemButton>
            );

            return (
              <React.Fragment key={item.label}>
                <ListItem disablePadding sx={{ display: 'block', mb: 0.5 }}>
                  {isCollapsed && !isMobile ? (
                    <Tooltip title={item.label} placement="right">
                      {menuButton}
                    </Tooltip>
                  ) : (
                    menuButton
                  )}
                </ListItem>
                {(!isCollapsed || isMobile) && (
                  <Collapse in={isExpanded} timeout="auto" unmountOnExit>
                    <List
                      component="div"
                      disablePadding
                      sx={{ backgroundColor: 'rgba(0, 0, 0, 0.15)', py: 0.5 }}
                    >
                      {item.submenu.map((subItem) => {
                        const isActive = isNavItemActive(subItem.path);
                        return (
                          <ListItem key={subItem.path} disablePadding sx={{ display: 'block' }}>
                            <ListItemButton
                              selected={isActive}
                              onClick={(e) => {
                                e.stopPropagation();
                                handleNavigation(subItem.path);
                              }}
                              sx={{
                                pl: 4,
                                py: 0.75,
                                mx: 1,
                                borderRadius: 1,
                                color: isActive ? '#90caf9' : 'rgba(255, 255, 255, 0.75)',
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
                                  minWidth: 32,
                                  color: isActive ? '#90caf9' : 'rgba(255, 255, 255, 0.6)',
                                }}
                              >
                                {subItem.icon}
                              </ListItemIcon>
                              <ListItemText
                                primary={subItem.label}
                                primaryTypographyProps={{
                                  fontSize: '0.85rem',
                                  fontWeight: isActive ? 600 : 400,
                                }}
                              />
                            </ListItemButton>
                          </ListItem>
                        );
                      })}
                    </List>
                  </Collapse>
                )}
              </React.Fragment>
            );
          } else if (item.path) {
            const isActive = isNavItemActive(item.path);

            const itemButton = (
              <ListItemButton
                selected={isActive}
                onClick={() => item.path && handleNavigation(item.path)}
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
                  {item.icon}
                </ListItemIcon>
                {(!isCollapsed || isMobile) && (
                  <ListItemText
                    primary={item.label}
                    primaryTypographyProps={{
                      fontSize: '0.9rem',
                      fontWeight: isActive ? 600 : 400,
                    }}
                  />
                )}
              </ListItemButton>
            );

            return (
              <ListItem key={item.path} disablePadding sx={{ display: 'block', mb: 0.5 }}>
                {isCollapsed && !isMobile ? (
                  <Tooltip title={item.label} placement="right">
                    {itemButton}
                  </Tooltip>
                ) : (
                  itemButton
                )}
              </ListItem>
            );
          }
          return null;
        })}
      </List>
    </Box>
  );

  const MobileMenuButton = () => (
    <IconButton
      color="inherit"
      aria-label="open drawer"
      edge="start"
      onClick={handleDrawerToggle}
      sx={{
        mr: 2,
        display: { sm: 'none' },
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
  );

  if (variant === 'permanent' && !isMobile) {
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
      >
        {drawerContent}
      </Drawer>
    );
  }

  return (
    <>
      <Drawer
        variant={variant === 'permanent' ? 'temporary' : variant}
        open={open}
        onClose={variant === 'permanent' ? handleDrawerToggle : onClose}
        ModalProps={{
          keepMounted: true,
        }}
        sx={{
          display: { xs: 'block', sm: variant === 'permanent' ? 'none' : 'block' },
          '& .MuiDrawer-paper': {
            width: DRAWER_WIDTH,
            boxSizing: 'border-box',
            ...sidebarDarkStyles,
          },
        }}
      >
        {drawerContent}
      </Drawer>
      {variant === 'permanent' && <MobileMenuButton />}
    </>
  );
};

export default Navigation;
