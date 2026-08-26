import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';

// Mock the api module to avoid localStorage issues at import time
vi.mock('../services/api', () => ({
  default: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
    searchRead: vi.fn(),
  },
}));

import FormView from './FormView';

describe('FormView', () => {
  const mockOnSubmit = vi.fn();
  const mockOnCancel = vi.fn();

  const defaultProps = {
    title: 'Test Form',
    fields: [
      {
        name: 'name',
        label: 'Name',
        type: 'text' as const,
        required: true,
      },
      {
        name: 'email',
        label: 'Email',
        type: 'email' as const,
      },
    ],
    onSubmit: mockOnSubmit,
    onCancel: mockOnCancel,
  };

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('should render form with title and fields', () => {
    render(<FormView {...defaultProps} />);

    expect(screen.getByText('Test Form')).toBeInTheDocument();
    expect(screen.getByLabelText('Name')).toBeInTheDocument();
    expect(screen.getByLabelText('Email')).toBeInTheDocument();
  });

  it('should show required field indicator', () => {
    render(<FormView {...defaultProps} />);

    const nameField = screen.getByLabelText('Name');
    expect(nameField).toBeRequired();
  });

  it('should handle form submission', async () => {
    render(<FormView {...defaultProps} />);

    const nameField = screen.getByLabelText('Name');
    const emailField = screen.getByLabelText('Email');
    const submitButton = screen.getByRole('button', { name: /save/i });

    fireEvent.change(nameField, { target: { value: 'Test User' } });
    fireEvent.change(emailField, { target: { value: 'test@example.com' } });
    fireEvent.click(submitButton);

    await waitFor(() => {
      expect(mockOnSubmit).toHaveBeenCalledWith({
        name: 'Test User',
        email: 'test@example.com',
      });
    });
  });

  it('should validate required fields', async () => {
    render(<FormView {...defaultProps} />);

    const submitButton = screen.getByRole('button', { name: /save/i });
    fireEvent.click(submitButton);

    await waitFor(() => {
      expect(screen.getByText(/name is required/i)).toBeInTheDocument();
    });

    expect(mockOnSubmit).not.toHaveBeenCalled();
  });

  it('should handle cancel', () => {
    render(<FormView {...defaultProps} />);

    const cancelButton = screen.getByRole('button', { name: /cancel/i });
    fireEvent.click(cancelButton);

    expect(mockOnCancel).toHaveBeenCalled();
  });

  it('should display computed field indicator', () => {
    const fieldsWithComputed = [
      {
        name: 'total',
        label: 'Total',
        type: 'number' as const,
        computed: true,
      },
    ];

    render(
      <FormView
        {...defaultProps}
        fields={fieldsWithComputed}
      />
    );

    expect(screen.getByText(/computed/i)).toBeInTheDocument();
  });

  it('should disable computed fields', () => {
    const fieldsWithComputed = [
      {
        name: 'total',
        label: 'Total',
        type: 'number' as const,
        computed: true,
      },
    ];

    render(
      <FormView
        {...defaultProps}
        fields={fieldsWithComputed}
      />
    );

    const totalField = screen.getByLabelText('Total');
    expect(totalField).toBeDisabled();
  });

  it('should display server errors', () => {
    const serverErrors = {
      email: 'Email already exists',
    };

    render(
      <FormView
        {...defaultProps}
        serverErrors={serverErrors}
      />
    );

    expect(screen.getByText('Email already exists')).toBeInTheDocument();
  });

  // Sticky Header and Scrolling Tests
  it('should render sticky header', () => {
    render(<FormView {...defaultProps} />);

    const header = screen.getByText('Test Form');
    expect(header).toHaveClass('sticky-header');
  });

  it('should handle scrolling and sticky header', async () => {
    render(<FormView {...defaultProps} />);

    const form = screen.getByRole('form');
    fireEvent.scroll(form, { target: { scrollTop: 1000 } });

    await waitFor(() => {
      expect(screen.getByText('Test Form')).toHaveClass('sticky-header');
    });
  });
});
