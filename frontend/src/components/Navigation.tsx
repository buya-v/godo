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
} from '@mui/icons-material';
import ThemeToggle from './ThemeToggle';

const drawerWidth = 240;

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
      { label: 'Companies', icon: <BusinessIcon />, path: '/companies' },
      { label: 'Users', icon: <PersonIcon />, path: '/users' },
      { label: 'Groups', icon: <PeopleIcon />, path: '/groups' },
      { label: 'Access Rights', icon: <SecurityIcon />, path: '/access-rights' },
      { label: 'Field Access Rights', icon: <SecurityIcon />, path: '/field-access-rights' },
      { label: 'Record Rules', icon: <SecurityIcon />, path: '/record-rules' },
    ],
  },
];

interface NavigationProps {
  open?: boolean;
  onClose?: () => void;
  variant?: 'permanent' | 'persistent' | 'temporary';
}

const Navigation: React.FC<NavigationProps> = ({
  open: controlledOpen,
  onClose,
  variant = 'permanent',
}) => {
  const navigate = useNavigate();
  const location = useLocation();
  const theme = useTheme();
  const isMobile = useMediaQuery(theme.breakpoints.down('sm'));
  const [mobileOpen, setMobileOpen] = useState(false);
  const [expandedMenus, setExpandedMenus] = useState<{ [key: string]: boolean }>({});

  const isNavItemActive = (path: string): boolean => {
    if (path === '/') {
      return location.pathname === '/';
    }
    // Match if the current path is the exact path or a sub-path.
    // e.g., path '/partners' should be active for '/partners/1'
    return location.pathname === path || location.pathname.startsWith(`${path}/`);
  };

  // Use controlled open if provided, otherwise use mobile state
  const open = controlledOpen !== undefined ? controlledOpen : isMobile ? mobileOpen : true;

  // Initialize expanded menus based on current location
  // Keep menus expanded if they have an active submenu item
  useEffect(() => {
    setExpandedMenus((prevExpanded) => {
      const newExpandedMenus: { [key: string]: boolean } = { ...prevExpanded };
      menuItems.forEach((item) => {
        if (item.submenu) {
          const hasActiveSubmenu = item.submenu.some((subItem) => isNavItemActive(subItem.path));
          if (hasActiveSubmenu) {
            // Always expand if there's an active submenu item
            newExpandedMenus[item.label] = true;
          }
          // Otherwise, preserve the current state (don't collapse on navigation)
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
    setExpandedMenus((prev) => ({
      ...prev,
      [label]: !prev[label],
    }));
  };

  const drawerContent = (
    <Box>
      <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
        <Typography variant="h6" noWrap component="div">
          godo
        </Typography>
        <ThemeToggle />
      </Toolbar>
      <Divider />
      <List>
        {menuItems.map((item) => {
          if (item.submenu) {
            // Menu item with submenu
            const isExpanded = expandedMenus[item.label] || false;
            const hasActiveSubmenu = item.submenu.some((subItem) => isNavItemActive(subItem.path));

            return (
              <React.Fragment key={item.label}>
                <ListItem disablePadding>
                  <ListItemButton 
                    onClick={(e) => {
                      e.stopPropagation();
                      handleMenuToggle(item.label);
                    }}
                  >
                    <ListItemIcon sx={{ color: hasActiveSubmenu ? 'primary.main' : 'inherit' }}>
                      {item.icon}
                    </ListItemIcon>
                    <ListItemText primary={item.label} />
                    {isExpanded ? <ExpandLess /> : <ExpandMore />}
                  </ListItemButton>
                </ListItem>
                <Collapse in={isExpanded} timeout="auto" unmountOnExit>
                  <List component="div" disablePadding>
                    {item.submenu.map((subItem) => {
                      const isActive = isNavItemActive(subItem.path);
                      return (
                        <ListItem key={subItem.path} disablePadding>
                          <ListItemButton
                            selected={isActive}
                            onClick={(e) => {
                              e.stopPropagation();
                              handleNavigation(subItem.path);
                            }}
                            sx={{ pl: 4 }}
                          >
                            <ListItemIcon sx={{ color: isActive ? 'primary.main' : 'inherit', minWidth: 40 }}>
                              {subItem.icon}
                            </ListItemIcon>
                            <ListItemText primary={subItem.label} />
                          </ListItemButton>
                        </ListItem>
                      );
                    })}
                  </List>
                </Collapse>
              </React.Fragment>
            );
          } else if (item.path) {
            // Regular menu item
            const isActive = isNavItemActive(item.path);
            return (
              <ListItem key={item.path} disablePadding>
                <ListItemButton
                  selected={isActive}
                  onClick={() => item.path && handleNavigation(item.path)}
                >
                  <ListItemIcon sx={{ color: isActive ? 'primary.main' : 'inherit' }}>
                    {item.icon}
                  </ListItemIcon>
                  <ListItemText primary={item.label} />
                </ListItemButton>
              </ListItem>
            );
          }
          return null;
        })}
      </List>
    </Box>
  );

  // Render mobile menu button
  const MobileMenuButton = () => (
    <IconButton
      color="inherit"
      aria-label="open drawer"
      edge="start"
      onClick={handleDrawerToggle}
      sx={{ mr: 2, display: { sm: 'none' } }}
    >
      <MenuIcon />
    </IconButton>
  );

  // Use responsive drawer: temporary on mobile, permanent on desktop
  if (variant === 'permanent' && !isMobile) {
    return (
      <>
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
        >
          {drawerContent}
        </Drawer>
      </>
    );
  }

  return (
    <>
      <Drawer
        variant="temporary"
        open={open}
        onClose={handleDrawerToggle}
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
      <MobileMenuButton />
    </>
  );
};

export default Navigation;

