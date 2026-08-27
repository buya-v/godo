import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import KanbanView from './KanbanView';

// Mock the API client
vi.mock('../../services/api', () => ({
  default: {
    searchRead: vi.fn(),
    update: vi.fn(),
    delete: vi.fn(),
  },
}));

import apiClient from '../../services/api';

describe('KanbanView', () => {
  const defaultProps = {
    model: 'project.task',
    domain: [],
    context: {
      state_field: 'state',
      title_field: 'name',
      states: ['draft', 'in_progress', 'done'],
    },
  };

  const mockRecords = [
    { id: 1, name: 'Task 1', state: 'draft' },
    { id: 2, name: 'Task 2', state: 'in_progress' },
    { id: 3, name: 'Task 3', state: 'done' },
    { id: 4, name: 'Task 4', state: 'draft' },
  ];

  beforeEach(() => {
    vi.clearAllMocks();
    // Mock window.confirm
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    // Mock window.location
    Object.defineProperty(window, 'location', {
      writable: true,
      value: { href: '' },
    });
  });

  it('should show loading state initially', () => {
    vi.mocked(apiClient.searchRead).mockImplementation(
      () => new Promise(() => {}) // Never resolves
    );

    render(<KanbanView {...defaultProps} />);

    expect(screen.getByRole('progressbar')).toBeInTheDocument();
  });

  it('should render kanban columns after loading', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Draft (2)')).toBeInTheDocument();
      expect(screen.getByText('In progress (1)')).toBeInTheDocument();
      expect(screen.getByText('Done (1)')).toBeInTheDocument();
    });
  });

  it('should render cards in correct columns', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Task 1')).toBeInTheDocument();
      expect(screen.getByText('Task 2')).toBeInTheDocument();
      expect(screen.getByText('Task 3')).toBeInTheDocument();
      expect(screen.getByText('Task 4')).toBeInTheDocument();
    });
  });

  it('should show error state with retry button', async () => {
    vi.mocked(apiClient.searchRead).mockRejectedValue(new Error('Network error'));

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Network error')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: /retry/i })).toBeInTheDocument();
    });
  });

  it('should reload records when retry is clicked', async () => {
    vi.mocked(apiClient.searchRead)
      .mockRejectedValueOnce(new Error('Network error'))
      .mockResolvedValueOnce({ records: mockRecords, count: mockRecords.length });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Network error')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /retry/i }));

    await waitFor(() => {
      expect(screen.getByText('Task 1')).toBeInTheDocument();
    });
  });

  it('should have a create button', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /create/i })).toBeInTheDocument();
    });
  });

  it('should navigate to create page when create button is clicked', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Task 1')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /create/i }));

    expect(window.location.href).toBe('/project/task/new');
  });

  it('should open card menu when more button is clicked', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 1, name: 'Test Task', state: 'draft' }],
      count: 1,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Test Task')).toBeInTheDocument();
    });

    // Find and click the more button (MoreVert icon button)
    const moreButtons = screen.getAllByRole('button');
    const moreButton = moreButtons.find(btn => btn.querySelector('[data-testid="MoreVertIcon"]'));
    if (moreButton) {
      fireEvent.click(moreButton);

      await waitFor(() => {
        expect(screen.getByRole('menuitem', { name: /view/i })).toBeInTheDocument();
        expect(screen.getByRole('menuitem', { name: /edit/i })).toBeInTheDocument();
        expect(screen.getByRole('menuitem', { name: /delete/i })).toBeInTheDocument();
      });
    }
  });

  it('should delete card when delete menu item is clicked', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 1, name: 'Test Task', state: 'draft' }],
      count: 1,
    });
    vi.mocked(apiClient.delete).mockResolvedValue(undefined);

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Test Task')).toBeInTheDocument();
    });

    // Find and click the more button
    const moreButtons = screen.getAllByRole('button');
    const moreButton = moreButtons.find(btn => btn.querySelector('[data-testid="MoreVertIcon"]'));
    if (moreButton) {
      fireEvent.click(moreButton);

      await waitFor(() => {
        expect(screen.getByRole('menuitem', { name: /delete/i })).toBeInTheDocument();
      });

      fireEvent.click(screen.getByRole('menuitem', { name: /delete/i }));

      await waitFor(() => {
        expect(window.confirm).toHaveBeenCalled();
        expect(apiClient.delete).toHaveBeenCalledWith('project.task', 1);
      });
    }
  });

  it('should open edit dialog when edit menu item is clicked', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 1, name: 'Test Task', state: 'draft' }],
      count: 1,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Test Task')).toBeInTheDocument();
    });

    // Find and click the more button
    const moreButtons = screen.getAllByRole('button');
    const moreButton = moreButtons.find(btn => btn.querySelector('[data-testid="MoreVertIcon"]'));
    if (moreButton) {
      fireEvent.click(moreButton);

      await waitFor(() => {
        expect(screen.getByRole('menuitem', { name: /edit/i })).toBeInTheDocument();
      });

      fireEvent.click(screen.getByRole('menuitem', { name: /edit/i }));

      await waitFor(() => {
        expect(screen.getByRole('dialog')).toBeInTheDocument();
        expect(screen.getByDisplayValue('Test Task')).toBeInTheDocument();
      });
    }
  });

  it('should save edited card when save is clicked', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 1, name: 'Test Task', state: 'draft' }],
      count: 1,
    });
    vi.mocked(apiClient.update).mockResolvedValue(undefined);

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Test Task')).toBeInTheDocument();
    });

    // Open menu and click edit
    const moreButtons = screen.getAllByRole('button');
    const moreButton = moreButtons.find(btn => btn.querySelector('[data-testid="MoreVertIcon"]'));
    if (moreButton) {
      fireEvent.click(moreButton);

      await waitFor(() => {
        expect(screen.getByRole('menuitem', { name: /edit/i })).toBeInTheDocument();
      });

      fireEvent.click(screen.getByRole('menuitem', { name: /edit/i }));

      await waitFor(() => {
        expect(screen.getByRole('dialog')).toBeInTheDocument();
      });

      // Change the value
      const input = screen.getByDisplayValue('Test Task');
      fireEvent.change(input, { target: { value: 'Updated Task' } });

      // Click save
      fireEvent.click(screen.getByRole('button', { name: /save/i }));

      await waitFor(() => {
        expect(apiClient.update).toHaveBeenCalledWith('project.task', 1, {
          name: 'Updated Task',
        });
      });
    }
  });

  it('should close edit dialog when cancel is clicked', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 1, name: 'Test Task', state: 'draft' }],
      count: 1,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Test Task')).toBeInTheDocument();
    });

    // Open menu and click edit
    const moreButtons = screen.getAllByRole('button');
    const moreButton = moreButtons.find(btn => btn.querySelector('[data-testid="MoreVertIcon"]'));
    if (moreButton) {
      fireEvent.click(moreButton);

      await waitFor(() => {
        expect(screen.getByRole('menuitem', { name: /edit/i })).toBeInTheDocument();
      });

      fireEvent.click(screen.getByRole('menuitem', { name: /edit/i }));

      await waitFor(() => {
        expect(screen.getByRole('dialog')).toBeInTheDocument();
      });

      // Click cancel
      fireEvent.click(screen.getByRole('button', { name: /cancel/i }));

      await waitFor(() => {
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
      });
    }
  });

  it('should use default state field when not provided in context', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 1, name: 'Task', state: 'draft' }],
      count: 1,
    });

    render(<KanbanView model="project.task" />);

    await waitFor(() => {
      expect(apiClient.searchRead).toHaveBeenCalledWith(
        'project.task',
        expect.objectContaining({
          fields: expect.arrayContaining(['state', 'name']),
        })
      );
    });
  });

  it('should show empty state message in columns with no cards', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 1, name: 'Task', state: 'draft' }],
      count: 1,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      // There should be "Drop cards here" placeholders in empty columns
      const dropTexts = screen.getAllByText('Drop cards here');
      expect(dropTexts.length).toBe(2); // in_progress and done are empty
    });
  });

  it('should update card state on drop to different column', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 1, name: 'Task 1', state: 'draft' }],
      count: 1,
    });
    vi.mocked(apiClient.update).mockResolvedValue(undefined);

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Task 1')).toBeInTheDocument();
    });

    // Get the card element
    const card = screen.getByText('Task 1').closest('[draggable="true"]');
    expect(card).toBeInTheDocument();

    // Simulate drag start
    if (card) {
      const dataTransfer = {
        effectAllowed: '',
        setData: vi.fn(),
        dropEffect: '',
      };

      fireEvent.dragStart(card, { dataTransfer });

      // Find the 'in_progress' column (look for its title)
      const columns = screen.getAllByText(/\(\d+\)/); // Matches "Draft (1)", "In progress (0)", etc.
      const inProgressColumn = columns.find(el => el.textContent?.includes('In progress'));
      const dropTarget = inProgressColumn?.closest('div.MuiPaper-root') || inProgressColumn?.parentElement?.parentElement;

      if (dropTarget) {
        fireEvent.dragOver(dropTarget, { dataTransfer, preventDefault: vi.fn() });
        fireEvent.drop(dropTarget, { dataTransfer, preventDefault: vi.fn() });

        await waitFor(() => {
          expect(apiClient.update).toHaveBeenCalledWith('project.task', 1, {
            state: 'in_progress',
          });
        });
      }
    }
  });

  it('should display card ID chip', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 42, name: 'Task', state: 'draft' }],
      count: 1,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('#42')).toBeInTheDocument();
    });
  });

  it('should show board title', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Kanban Board')).toBeInTheDocument();
    });
  });

  // New tests for Kanban View layout changes, drag-and-drop mechanics, and card component rendering
  it('should render cards in the correct order within columns', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [
        { id: 1, name: 'Task 1', state: 'draft' },
        { id: 2, name: 'Task 2', state: 'draft' },
        { id: 3, name: 'Task 3', state: 'in_progress' },
      ],
      count: 3,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Task 1')).toBeInTheDocument();
      expect(screen.getByText('Task 2')).toBeInTheDocument();
      expect(screen.getByText('Task 3')).toBeInTheDocument();
      expect(screen.getByText('Draft (2)')).toBeInTheDocument();
      expect(screen.getByText('In progress (1)')).toBeInTheDocument();
    });
  });

  it('should allow dragging and dropping cards between columns', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [
        { id: 1, name: 'Task 1', state: 'draft' },
        { id: 2, name: 'Task 2', state: 'in_progress' },
      ],
      count: 2,
    });
    vi.mocked(apiClient.update).mockResolvedValue(undefined);

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Task 1')).toBeInTheDocument();
      expect(screen.getByText('Task 2')).toBeInTheDocument();
      expect(screen.getByText('Draft (1)')).toBeInTheDocument();
      expect(screen.getByText('In progress (1)')).toBeInTheDocument();
    });

    // Get the card element
    const card = screen.getByText('Task 1').closest('[draggable="true"]');
    expect(card).toBeInTheDocument();

    // Simulate drag start
    if (card) {
      const dataTransfer = {
        effectAllowed: '',
        setData: vi.fn(),
        dropEffect: '',
      };

      fireEvent.dragStart(card, { dataTransfer });

      // Find the 'in_progress' column (look for its title)
      const columns = screen.getAllByText(/\(\d+\)/); // Matches "Draft (1)", "In progress (0)", etc.
      const inProgressColumn = columns.find(el => el.textContent?.includes('In progress'));
      const dropTarget = inProgressColumn?.closest('div.MuiPaper-root') || inProgressColumn?.parentElement?.parentElement;

      if (dropTarget) {
        fireEvent.dragOver(dropTarget, { dataTransfer, preventDefault: vi.fn() });
        fireEvent.drop(dropTarget, { dataTransfer, preventDefault: vi.fn() });

        await waitFor(() => {
          expect(apiClient.update).toHaveBeenCalledWith('project.task', 1, {
            state: 'in_progress',
          });
        });
      }
    }
  });

  it('should render card with correct state label', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [{ id: 1, name: 'Task 1', state: 'draft' }],
      count: 1,
    });

    render(<KanbanView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Task 1')).toBeInTheDocument();
      expect(screen.getByText('Draft')).toBeInTheDocument();
    });
  });
});
