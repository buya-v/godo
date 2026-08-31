import type { SxProps, Theme } from '@mui/material/styles';

/** Shared Odoo-like field treatment: quiet at rest, visible on interaction. */
export const borderlessFieldSx: SxProps<Theme> = {
  '& .MuiOutlinedInput-root': {
    backgroundColor: 'action.hover',
    transition: (theme) => theme.transitions.create(['background-color', 'box-shadow']),
    '& fieldset': { borderColor: 'transparent' },
    '&:hover fieldset': { borderColor: 'divider' },
    '&.Mui-focused': {
      backgroundColor: 'background.paper',
      boxShadow: (theme) => `0 0 0 1px ${theme.palette.primary.main}`,
    },
    '&.Mui-focused fieldset': { borderColor: 'primary.main' },
    '&.Mui-error fieldset': { borderColor: 'error.main' },
    '&.Mui-disabled': { backgroundColor: 'action.disabledBackground' },
  },
};
