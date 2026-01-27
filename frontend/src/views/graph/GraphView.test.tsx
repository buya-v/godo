import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import GraphView from './GraphView';

// Mock the API client
vi.mock('../../services/api', () => ({
  default: {
    searchRead: vi.fn(),
  },
}));

// Mock recharts to avoid rendering issues in tests
vi.mock('recharts', () => ({
  ResponsiveContainer: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="responsive-container">{children}</div>
  ),
  LineChart: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="line-chart">{children}</div>
  ),
  BarChart: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="bar-chart">{children}</div>
  ),
  PieChart: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="pie-chart">{children}</div>
  ),
  AreaChart: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="area-chart">{children}</div>
  ),
  RadarChart: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="radar-chart">{children}</div>
  ),
  Line: () => null,
  Bar: () => null,
  Pie: () => null,
  Cell: () => null,
  Area: () => null,
  Radar: () => null,
  XAxis: () => null,
  YAxis: () => null,
  CartesianGrid: () => null,
  Tooltip: () => null,
  Legend: () => null,
  PolarGrid: () => null,
  PolarAngleAxis: () => null,
  PolarRadiusAxis: () => null,
}));

import apiClient from '../../services/api';

describe('GraphView', () => {
  const defaultProps = {
    model: 'sale.order',
    domain: [],
    context: {
      chart_type: 'bar',
      x_field: 'name',
      y_field: 'id',
    },
  };

  const mockRecords = [
    { id: 1, name: 'Order 1' },
    { id: 2, name: 'Order 2' },
    { id: 3, name: 'Order 3' },
  ];

  // Helper to get select elements by index
  // Order: 0 = Chart Type, 1 = X Axis, 2 = Y Axis
  const getChartTypeSelect = () => screen.getAllByRole('combobox')[0];
  const getXAxisSelect = () => screen.getAllByRole('combobox')[1];

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should show loading state initially', () => {
    vi.mocked(apiClient.searchRead).mockImplementation(
      () => new Promise(() => {}) // Never resolves
    );

    render(<GraphView {...defaultProps} />);

    expect(screen.getByRole('progressbar')).toBeInTheDocument();
  });

  it('should render graph view with controls after loading', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Graph View')).toBeInTheDocument();
      // Check for 3 comboboxes (Chart Type, X Axis, Y Axis)
      expect(screen.getAllByRole('combobox')).toHaveLength(3);
    });
  });

  it('should show error state with retry button', async () => {
    vi.mocked(apiClient.searchRead).mockRejectedValue(new Error('Network error'));

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Network error')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: /retry/i })).toBeInTheDocument();
    });
  });

  it('should reload data when retry is clicked', async () => {
    vi.mocked(apiClient.searchRead)
      .mockRejectedValueOnce(new Error('Network error'))
      .mockResolvedValueOnce({ records: mockRecords, count: mockRecords.length });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Network error')).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('button', { name: /retry/i }));

    await waitFor(() => {
      expect(screen.getByText('Graph View')).toBeInTheDocument();
    });
  });

  it('should display bar chart by default', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByTestId('bar-chart')).toBeInTheDocument();
    });
  });

  it('should display "No data" message when records are empty', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: [],
      count: 0,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('No data to display')).toBeInTheDocument();
    });
  });

  it('should display summary stats', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Total Records')).toBeInTheDocument();
      expect(screen.getByText('Total Value')).toBeInTheDocument();
      expect(screen.getByText('Average Value')).toBeInTheDocument();
      expect(screen.getByText('3')).toBeInTheDocument(); // Total records
    });
  });

  it('should change chart type when selection changes', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByTestId('bar-chart')).toBeInTheDocument();
    });

    // Open the chart type dropdown (first combobox)
    fireEvent.mouseDown(getChartTypeSelect());

    // Select Line Chart
    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Line Chart' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Line Chart' }));

    await waitFor(() => {
      expect(screen.getByTestId('line-chart')).toBeInTheDocument();
    });
  });

  it('should change to pie chart', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByTestId('bar-chart')).toBeInTheDocument();
    });

    fireEvent.mouseDown(getChartTypeSelect());

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Pie Chart' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Pie Chart' }));

    await waitFor(() => {
      expect(screen.getByTestId('pie-chart')).toBeInTheDocument();
    });
  });

  it('should change to area chart', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByTestId('bar-chart')).toBeInTheDocument();
    });

    fireEvent.mouseDown(getChartTypeSelect());

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Area Chart' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Area Chart' }));

    await waitFor(() => {
      expect(screen.getByTestId('area-chart')).toBeInTheDocument();
    });
  });

  it('should change to radar chart', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByTestId('bar-chart')).toBeInTheDocument();
    });

    fireEvent.mouseDown(getChartTypeSelect());

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Radar Chart' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Radar Chart' }));

    await waitFor(() => {
      expect(screen.getByTestId('radar-chart')).toBeInTheDocument();
    });
  });

  it('should change to donut chart', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByTestId('bar-chart')).toBeInTheDocument();
    });

    fireEvent.mouseDown(getChartTypeSelect());

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Donut Chart' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'Donut Chart' }));

    await waitFor(() => {
      // Donut uses PieChart internally
      expect(screen.getByTestId('pie-chart')).toBeInTheDocument();
    });
  });

  it('should call API with correct parameters', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(apiClient.searchRead).toHaveBeenCalledWith(
        'sale.order',
        expect.objectContaining({
          domain: [],
          fields: expect.arrayContaining(['id', 'name']),
          limit: 1000,
        })
      );
    });
  });

  it('should use default values when context is empty', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView model="res.partner" />);

    await waitFor(() => {
      expect(apiClient.searchRead).toHaveBeenCalledWith(
        'res.partner',
        expect.objectContaining({
          fields: expect.arrayContaining(['id', 'name']),
        })
      );
    });
  });

  it('should reload data when x axis field changes', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Graph View')).toBeInTheDocument();
    });

    // Clear mock to track new calls
    vi.mocked(apiClient.searchRead).mockClear();
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    // Change X axis (second combobox)
    fireEvent.mouseDown(getXAxisSelect());

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'ID' })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole('option', { name: 'ID' }));

    await waitFor(() => {
      expect(apiClient.searchRead).toHaveBeenCalled();
    });
  });

  it('should have all chart type options available', async () => {
    vi.mocked(apiClient.searchRead).mockResolvedValue({
      records: mockRecords,
      count: mockRecords.length,
    });

    render(<GraphView {...defaultProps} />);

    await waitFor(() => {
      expect(screen.getByText('Graph View')).toBeInTheDocument();
    });

    fireEvent.mouseDown(getChartTypeSelect());

    await waitFor(() => {
      expect(screen.getByRole('option', { name: 'Line Chart' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Bar Chart' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Area Chart' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Pie Chart' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Donut Chart' })).toBeInTheDocument();
      expect(screen.getByRole('option', { name: 'Radar Chart' })).toBeInTheDocument();
    });
  });
});
