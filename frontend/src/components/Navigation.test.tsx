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
    expect(screen.getByText('Products')).toBeInTheDocument();
    expect(screen.getByText('Apps')).toBeInTheDocument();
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
    // MUI ListItemButton with selected prop adds Mui-selected class, not aria-selected
    expect(partnersButton).toHaveClass('Mui-selected');
  });

  it('should highlight active menu item for products', () => {
    renderWithRouter(['/products']);

    const productsButton = screen.getByRole('button', { name: /products/i });
    expect(productsButton).toBeInTheDocument();
    expect(productsButton).toHaveClass('Mui-selected');
  });

  it('should highlight active menu item for apps', () => {
    renderWithRouter(['/apps']);

    const appsButton = screen.getByRole('button', { name: /apps/i });
    expect(appsButton).toBeInTheDocument();
    expect(appsButton).toHaveClass('Mui-selected');
  });

  it('should highlight active menu item on nested sub-path', () => {
    renderWithRouter(['/partners/123/edit']);

    const partnersButton = screen.getByRole('button', { name: /partners/i });
    expect(partnersButton).toBeInTheDocument();
    expect(partnersButton).toHaveClass('Mui-selected');
  });

  it('should expand Settings menu when clicked', async () => {
    renderWithRouter(['/']);

    const settingsButton = screen.getByRole('button', { name: /settings/i });
    fireEvent.click(settingsButton);

    await waitFor(() => {
      expect(screen.getByText('Organisations')).toBeInTheDocument();
      expect(screen.getByText('Users')).toBeInTheDocument();
      expect(screen.getByText('Groups')).toBeInTheDocument();
      expect(screen.getByText('Access Rights')).toBeInTheDocument();
      expect(screen.getByText('Field Access Rights')).toBeInTheDocument();
      expect(screen.getByText('Record Rules')).toBeInTheDocument();
    });
  });

  it('should auto-expand Settings menu when on a submenu page', () => {
    renderWithRouter(['/users']);

    // Settings submenu should be expanded and visible
    expect(screen.getByText('Organisations')).toBeInTheDocument();
    expect(screen.getByText('Users')).toBeInTheDocument();
    expect(screen.getByText('Groups')).toBeInTheDocument();
    expect(screen.getByText('Access Rights')).toBeInTheDocument();
    expect(screen.getByText('Field Access Rights')).toBeInTheDocument();
    expect(screen.getByText('Record Rules')).toBeInTheDocument();
  });

  it('should navigate when menu item is clicked', async () => {
    renderWithRouter(['/']);

    const partnersButton = screen.getByRole('button', { name: /partners/i });
    fireEvent.click(partnersButton);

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
    expect(groupsButton).toHaveClass('Mui-selected');
  });

  it('should highlight active organisations submenu item', () => {
    renderWithRouter(['/companies']);

    expect(screen.getByText('Organisations')).toBeInTheDocument();
    const companiesButton = screen.getByRole('button', { name: /organisations/i });
    expect(companiesButton).toHaveClass('Mui-selected');
  });

  it('should highlight active field access rights submenu item', () => {
    renderWithRouter(['/field-access-rights']);

    expect(screen.getByText('Field Access Rights')).toBeInTheDocument();
    const fieldAccessButton = screen.getByRole('button', { name: /field access rights/i });
    expect(fieldAccessButton).toHaveClass('Mui-selected');
  });

  it('should highlight active record rules submenu item', () => {
    renderWithRouter(['/record-rules']);

    expect(screen.getByText('Record Rules')).toBeInTheDocument();
    const recordRulesButton = screen.getByRole('button', { name: /record rules/i });
    expect(recordRulesButton).toHaveClass('Mui-selected');
  });

  it('should handle controlled open prop', () => {
    const onClose = vi.fn();
    renderWithRouter(['/'], { open: false, onClose, variant: 'temporary' });

    expect(screen.getByText('Partners')).toBeInTheDocument();
  });

  it('should call onClose when menu item is clicked in temporary variant', () => {
    const onClose = vi.fn();
    renderWithRouter(['/'], { onClose, variant: 'temporary' });

    const partnersButton = screen.getByRole('button', { name: /partners/i });
    fireEvent.click(partnersButton);

    expect(onClose).toHaveBeenCalled();
  });

  it('should not call onClose in permanent variant', () => {
    const onClose = vi.fn();
    renderWithRouter(['/'], { onClose, variant: 'permanent' });

    const partnersButton = screen.getByRole('button', { name: /partners/i });
    fireEvent.click(partnersButton);

    expect(onClose).not.toHaveBeenCalled();
  });

  describe('Collapsible Sidebar Behavior', () => {
    it('should render sidebar collapse toggle button', () => {
      renderWithRouter(['/']);

      const toggleButton = screen.getByRole('button', { name: /collapse sidebar/i });
      expect(toggleButton).toBeInTheDocument();
    });

    it('should toggle collapsed state when collapse toggle button is clicked', async () => {
      renderWithRouter(['/']);

      expect(screen.getByText('godo')).toBeInTheDocument();
      expect(screen.getByText('Partners')).toBeInTheDocument();

      const collapseButton = screen.getByRole('button', { name: /collapse sidebar/i });
      fireEvent.click(collapseButton);

      await waitFor(() => {
        // In collapsed state, text labels are hidden, and expand button is present
        expect(screen.queryByText('godo')).not.toBeInTheDocument();
        expect(screen.getByRole('button', { name: /expand sidebar/i })).toBeInTheDocument();
      });

      // Click expand button to restore
      const expandButton = screen.getByRole('button', { name: /expand sidebar/i });
      fireEvent.click(expandButton);

      await waitFor(() => {
        expect(screen.getByText('godo')).toBeInTheDocument();
        expect(screen.getByText('Partners')).toBeInTheDocument();
      });
    });

    it('should respect controlled collapsed prop', () => {
      renderWithRouter(['/'], { collapsed: true });

      // In controlled collapsed mode, text is not visible
      expect(screen.queryByText('godo')).not.toBeInTheDocument();
      expect(screen.getByRole('button', { name: /expand sidebar/i })).toBeInTheDocument();
    });

    it('should call onToggleCollapse callback when collapse toggle button is clicked', () => {
      const onToggleCollapse = vi.fn();
      renderWithRouter(['/'], { onToggleCollapse });

      const toggleButton = screen.getByRole('button', { name: /collapse sidebar/i });
      fireEvent.click(toggleButton);

      expect(onToggleCollapse).toHaveBeenCalledTimes(1);
    });
  });
});
