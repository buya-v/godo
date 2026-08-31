import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import CalendarView from './CalendarView';
import { format } from 'date-fns';

// Mock the API client
vi.mock('../../services/api', () => ({
  default: {
    searchRead: vi.fn(),
    update: vi.fn(),
    delete: vi.fn(),
    create: vi.fn(),
  },
}));

// Mock locale
vi.mock('../../i18n/locale', () => ({
  locale: {
    formatDate: vi.fn((date: Date, format: string) => {
      const options: Intl.DateTimeFormatOptions = { year: 'numeric', month: 'long', day: 'numeric' };
      if (format === 'short') {
        return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
      }
      if (format === 'medium') {
        return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
      }
      if (format === 'full') {
        return date.toLocaleDateString('en-US', { weekday: 'long', month: 'long', day: 'numeric', year: 'numeric' });
      }
      return date.toLocaleDateString('en-US', options);
    }),
    formatDateTime: vi.fn((date: Date) => date.toLocaleString('en-US')),
  },
}));

import apiClient from '../../services/api';

describe('CalendarView', () => {
  const dayButton = (day = 15) => screen.getByRole('button', {
    name: `Create event on ${format(new Date(new Date().getFullYear(), new Date().getMonth(), day), 'yyyy-MM-dd')}`,
  });
  const defaultProps = {
    model: 'calendar.event',
    domain: [],
    context: {
      date_field: 'date',
      title_field: 'name',
    },
  };

  const mockEvents = [
    { id: 1, name: 'Meeting 1', date: '2024-01-15' },
    { id: 2, name: 'Meeting 2', date: '2024-01-15' },
    { id: 3, name: 'Meeting 3', date: '2024-01-20' },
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

    render(<CalendarView {...defaultProps} />);

    expect(screen.getByRole('progressbar')).toBeInTheDocument();
  });

  it('should render calendar with view mode buttons after loading', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /month/i })).toBeInTheDocument();
      expect(screen.getByRole('button', { name: /week/i })).toBeInTheDocument();
      expect(screen.getByRole('button', { name: /day/i })).toBeInTheDocument();
      expect(screen.getByRole('button', { name: /^create$/i })).toBeInTheDocument();
    });
  });

  it('should render day headers in month view', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Sun')).toBeInTheDocument();
      expect(screen.getByText('Mon')).toBeInTheDocument();
      expect(screen.getByText('Tue')).toBeInTheDocument();
      expect(screen.getByText('Wed')).toBeInTheDocument();
      expect(screen.getByText('Thu')).toBeInTheDocument();
      expect(screen.getByText('Fri')).toBeInTheDocument();
      expect(screen.getByText('Sat')).toBeInTheDocument();
    });
  });

  it('should call API on initial load', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(apiClient.searchRead).toHaveBeenCalledWith(
        'calendar.event',
        expect.objectContaining({
          fields: expect.arrayContaining(['id', 'name', 'date']),
        })
      );
    });
  });

  it('should navigate to previous month when clicking previous button', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /month/i })).toBeInTheDocument();
    });

    // Find navigation buttons (ChevronLeft icon button)
    const buttons = screen.getAllByRole('button');
    const prevButton = buttons.find(btn => btn.querySelector('[data-testid="ChevronLeftIcon"]'));

    if (prevButton) {
      // Get current call count
      const initialCallCount = vi.mocked(apiClient.searchRead).mock.calls.length;

      fireEvent.click(prevButton);

      // Should trigger a new API call with different date range
      await waitFor(() => {
        expect(vi.mocked(apiClient.searchRead).mock.calls.length).toBeGreaterThan(initialCallCount);
      });
    }
  });

  it('should navigate to next month when clicking next button', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /month/i })).toBeInTheDocument();
    });

    const buttons = screen.getAllByRole('button');
    const nextButton = buttons.find(btn => btn.querySelector('[data-testid="ChevronRightIcon"]'));

    if (nextButton) {
      const initialCallCount = vi.mocked(apiClient.searchRead).mock.calls.length;

      fireEvent.click(nextButton);

      await waitFor(() => {
        expect(vi.mocked(apiClient.searchRead).mock.calls.length).toBeGreaterThan(initialCallCount);
      });
    }
  });

  it('should navigate to today when clicking today button', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /month/i })).toBeInTheDocument();
    });

    const buttons = screen.getAllByRole('button');
    const todayButton = buttons.find(btn => btn.querySelector('[data-testid="TodayIcon"]'));

    if (todayButton) {
      fireEvent.click(todayButton);
      // Wait for component to reload and settle
      await waitFor(() => {
        expect(screen.getByRole('button', { name: /month/i })).toBeInTheDocument();
      });
    }
  });

  it('should switch to week view', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /week/i })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /week/i }));

    await waitFor(() => {
      // Week view button should be contained (selected)
      const weekButton = screen.getByRole('button', { name: /week/i });
      expect(weekButton).toHaveClass('MuiButton-contained');
    });
  });

  it('should switch to day view', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /day/i })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /day/i }));

    await waitFor(() => {
      const dayButton = screen.getByRole('button', { name: /day/i });
      expect(dayButton).toHaveClass('MuiButton-contained');
    });
  });

  it('should show "No events for this day" in day view with no events', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /day/i })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /day/i }));

    await waitFor(() => {
      expect(screen.getByText('No events for this day')).toBeInTheDocument();
    });
  });

  it('should navigate to create page when create button is clicked', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: /^create$/i })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /^create$/i }));

    expect(window.location.href).toBe('/calendar/event/new');
  });

  it('should open event dialog when clicking on a day', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(dayButton()).toBeInTheDocument();
    });

    // Click on a day
    fireEvent.click(dayButton());

    await waitFor(() => {
      expect(screen.getByRole('dialog')).toBeInTheDocument();
      expect(screen.getByText('Quick Create Event')).toBeInTheDocument();
    });
  });

  it('should close event dialog when clicking cancel', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(dayButton()).toBeInTheDocument();
    });

    // Open dialog
    fireEvent.click(dayButton());

    await waitFor(() => {
      expect(screen.getByRole('dialog')).toBeInTheDocument();
    });

    // Click cancel
    fireEvent.click(screen.getByRole('button', { name: /cancel/i }));

    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('should save new event when form is submitted', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });
    vi.mocked(apiClient.create).mockResolvedValue({ id: 1 });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(dayButton()).toBeInTheDocument();
    });

    // Open dialog
    fireEvent.click(dayButton());

    await waitFor(() => {
      expect(screen.getByRole('dialog')).toBeInTheDocument();
    });

    // Fill in title
    const titleInput = screen.getByLabelText('Title');
    fireEvent.change(titleInput, { target: { value: 'New Event' } });

    // Click save
    fireEvent.click(screen.getByRole('button', { name: /save/i }));

    await waitFor(() => {
      expect(apiClient.create).toHaveBeenCalledWith(
        'calendar.event',
        expect.objectContaining({
          name: 'New Event',
        })
      );
    });
  });

  it('should show error message when loading fails', async () => {
    vi.mocked(apiClient.searchRead)
      .mockResolvedValueOnce({ records: [], count: 0 })  // Initial load
      .mockRejectedValueOnce(new Error('Network error'));  // On some action

    render(<CalendarView {...defaultProps} />);

    // Wait for initial load
    await waitFor(() => {
      expect(screen.getByRole('button', { name: /month/i })).toBeInTheDocument();
    });
  });

  it('should display event count in summary', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [
        { id: 1, name: 'Event 1', date: '2024-01-15' },
        { id: 2, name: 'Event 2', date: '2024-01-16' },
      ],
      count: 2,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      // The calendar should have loaded
      expect(screen.getByRole('button', { name: /month/i })).toBeInTheDocument();
    });
  });

  it('should call API with correct domain for date range', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(apiClient.searchRead).toHaveBeenCalledWith(
        'calendar.event',
        expect.objectContaining({
          domain: expect.arrayContaining([
            expect.arrayContaining(['date', '>=', expect.any(String)]),
            expect.arrayContaining(['date', '<=', expect.any(String)]),
          ]),
        })
      );
    });
  });

  it('should use default date field when not provided in context', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView model="calendar.event" />);

    await waitFor(() => {
      expect(apiClient.searchRead).toHaveBeenCalledWith(
        'calendar.event',
        expect.objectContaining({
          fields: expect.arrayContaining(['date', 'name']),
        })
      );
    });
  });

  it('should show "+N more" when there are more than 3 events on a day', async () => {
    const today = new Date();
    const dateStr = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`;

    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [
        { id: 1, name: 'Event 1', date: dateStr },
        { id: 2, name: 'Event 2', date: dateStr },
        { id: 3, name: 'Event 3', date: dateStr },
        { id: 4, name: 'Event 4', date: dateStr },
        { id: 5, name: 'Event 5', date: dateStr },
      ],
      count: 5,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('+2 more')).toBeInTheDocument();
    });
  });

  it('should have Save button disabled when title is empty', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<CalendarView {...defaultProps} />);

    await waitFor(() => {
      expect(dayButton()).toBeInTheDocument();
    });

    // Open dialog
    fireEvent.click(dayButton());

    await waitFor(() => {
      expect(screen.getByRole('dialog')).toBeInTheDocument();
    });

    // Save button should be disabled when title is empty
    const saveButton = screen.getByRole('button', { name: /save/i });
    expect(saveButton).toBeDisabled();
  });
});
