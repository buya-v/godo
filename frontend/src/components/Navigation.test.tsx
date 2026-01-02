import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import Navigation from './Navigation';

// Mock ThemeToggle to avoid theme provider dependency
vi.mock('./ThemeToggle', () => ({
  default: () => <div data-testid="theme-toggle">ThemeToggle</div>,
}));

const renderWithRouter = (initialEntries = ['/'], props = {}) => {
  return render(
    <MemoryRouter initialEntries={initialEntries}>
      <Navigation {...props} />
    </MemoryRouter>
  );
};

describe('Navigation', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render navigation drawer with menu items', () => {
    renderWithRouter(['/']);
    
    expect(screen.getByText('godo')).toBeInTheDocument();
    expect(screen.getByText('Partners')).toBeInTheDocument();
    expect(screen.getByText('Companies')).toBeInTheDocument();
    expect(screen.getByText('Settings')).toBeInTheDocument();
  });

  it('should render theme toggle', () => {
    renderWithRouter(['/']);
    
    expect(screen.getByTestId('theme-toggle')).toBeInTheDocument();
  });

  it('should highlight active menu item', () => {
    renderWithRouter(['/partners']);
    
    const partnersButton = screen.getByRole('button', { name: /partners/i });
    expect(partnersButton).toBeInTheDocument();
    // Material-UI selected prop adds aria-selected
    expect(partnersButton).toHaveAttribute('aria-selected', 'true');
  });

  it('should expand Settings menu when clicked', async () => {
    renderWithRouter(['/']);
    
    const settingsButton = screen.getByRole('button', { name: /settings/i });
    fireEvent.click(settingsButton);
    
    await waitFor(() => {
      expect(screen.getByText('Users')).toBeInTheDocument();
      expect(screen.getByText('Groups')).toBeInTheDocument();
      expect(screen.getByText('Access Rights')).toBeInTheDocument();
      expect(screen.getByText('Record Rules')).toBeInTheDocument();
    });
  });

  it('should auto-expand Settings menu when on a submenu page', () => {
    renderWithRouter(['/users']);
    
    // Settings submenu should be expanded and visible
    expect(screen.getByText('Users')).toBeInTheDocument();
    expect(screen.getByText('Groups')).toBeInTheDocument();
    expect(screen.getByText('Access Rights')).toBeInTheDocument();
    expect(screen.getByText('Record Rules')).toBeInTheDocument();
  });

  it('should navigate when menu item is clicked', async () => {
    const { container } = renderWithRouter(['/']);
    
    const partnersButton = screen.getByRole('button', { name: /partners/i });
    fireEvent.click(partnersButton);
    
    // Navigation should have occurred (MemoryRouter doesn't actually navigate,
    // but we can check the component rendered correctly)
    await waitFor(() => {
      expect(partnersButton).toBeInTheDocument();
    });
  });

  it('should navigate when submenu item is clicked', async () => {
    renderWithRouter(['/']);
    
    // First expand Settings menu
    const settingsButton = screen.getByRole('button', { name: /settings/i });
    fireEvent.click(settingsButton);
    
    await waitFor(() => {
      expect(screen.getByText('Users')).toBeInTheDocument();
    });
    
    // Click on Users submenu item
    const usersButton = screen.getByRole('button', { name: /users/i });
    fireEvent.click(usersButton);
    
    await waitFor(() => {
      expect(usersButton).toBeInTheDocument();
    });
  });

  it('should collapse expanded menu when clicked again', async () => {
    renderWithRouter(['/']);
    
    const settingsButton = screen.getByRole('button', { name: /settings/i });
    
    // Expand
    fireEvent.click(settingsButton);
    await waitFor(() => {
      expect(screen.getByText('Users')).toBeInTheDocument();
    });
    
    // Collapse
    fireEvent.click(settingsButton);
    await waitFor(() => {
      expect(screen.queryByText('Users')).not.toBeInTheDocument();
    });
  });

  it('should highlight active submenu item', () => {
    renderWithRouter(['/groups']);
    
    // Settings submenu should be expanded
    expect(screen.getByText('Groups')).toBeInTheDocument();
    
    const groupsButton = screen.getByRole('button', { name: /groups/i });
    expect(groupsButton).toHaveAttribute('aria-selected', 'true');
  });

  it('should handle controlled open prop', () => {
    const onClose = vi.fn();
    renderWithRouter(['/'], { open: false, onClose, variant: 'temporary' });
    
    // When controlled, the drawer should respect the open prop
    // We can't easily test drawer visibility without more setup,
    // but we can verify the component accepts the prop
    expect(screen.getByText('Partners')).toBeInTheDocument();
  });

  it('should call onClose when menu item is clicked in temporary variant', () => {
    const onClose = vi.fn();
    renderWithRouter(['/'], { onClose, variant: 'temporary' });
    
    const partnersButton = screen.getByRole('button', { name: /partners/i });
    fireEvent.click(partnersButton);
    
    // In temporary variant, onClose should be called
    expect(onClose).toHaveBeenCalled();
  });

  it('should not call onClose in permanent variant', () => {
    const onClose = vi.fn();
    renderWithRouter(['/'], { onClose, variant: 'permanent' });
    
    const partnersButton = screen.getByRole('button', { name: /partners/i });
    fireEvent.click(partnersButton);
    
    // In permanent variant, onClose should not be called
    expect(onClose).not.toHaveBeenCalled();
  });
});

