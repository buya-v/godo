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
} from '@mui/material';
import {
  People as PeopleIcon,
  Business as BusinessIcon,
  Person as PersonIcon,
  Security as SecurityIcon,
  Menu as MenuIcon,
} from '@mui/icons-material';
import ThemeToggle from './ThemeToggle';

const drawerWidth = 240;

interface MenuItem {
  label: string;
  icon: React.ReactNode;
  path: string;
}

const menuItems: MenuItem[] = [
  { label: 'Users', icon: <PersonIcon />, path: '/' },
  { label: 'Partners', icon: <PeopleIcon />, path: '/partners' },
  { label: 'Companies', icon: <BusinessIcon />, path: '/companies' },
  { label: 'Groups', icon: <PeopleIcon />, path: '/groups' },
  { label: 'Access Rights', icon: <SecurityIcon />, path: '/access-rights' },
  { label: 'Record Rules', icon: <SecurityIcon />, path: '/record-rules' },
];

interface NavigationProps {
  open?: boolean;
  onClose?: () => void;
  variant?: 'permanent' | 'persistent' | 'temporary';
}

const Navigation: React.FC<NavigationProps> = ({ 
  open: controlledOpen, 
  onClose,
  variant = 'permanent' 
}) => {
  const navigate = useNavigate();
  const location = useLocation();
  const theme = useTheme();
  const isMobile = useMediaQuery(theme.breakpoints.down('sm'));
  const [mobileOpen, setMobileOpen] = useState(false);
  
  // Use controlled open if provided, otherwise use mobile state
  const open = controlledOpen !== undefined ? controlledOpen : (isMobile ? mobileOpen : true);
  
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
          const isActive = item.path === '/' 
            ? location.pathname === '/' || location.pathname.startsWith('/users')
            : location.pathname === item.path || location.pathname.startsWith(item.path);
          return (
            <ListItem key={item.path} disablePadding>
              <ListItemButton
                selected={isActive}
                onClick={() => handleNavigation(item.path)}
              >
                <ListItemIcon sx={{ color: isActive ? 'primary.main' : 'inherit' }}>
                  {item.icon}
                </ListItemIcon>
                <ListItemText primary={item.label} />
              </ListItemButton>
            </ListItem>
          );
        })}
      </List>
    </Box>
  );

  // Use responsive drawer: temporary on mobile, permanent on desktop
  const [isMobile, setIsMobile] = React.useState(window.innerWidth < 600);
  
  React.useEffect(() => {
    const handleResize = () => {
      setIsMobile(window.innerWidth < 600);
    };
    window.addEventListener('resize', handleResize);
    return () => window.removeEventListener('resize', handleResize);
  }, []);

  if (variant === 'permanent' && !isMobile) {
    return (
      <Drawer
        variant="permanent"
        sx={{
          width: drawerWidth,
          flexShrink: 0,
          display: { xs: 'none', sm: 'block' }, // Hide on mobile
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

  return (
    <Drawer
      variant={variant}
      open={open}
      onClose={onClose}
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
};

export default Navigation;

