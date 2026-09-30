import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { vi } from 'vitest';
import CommandPalette from './CommandPalette';

const { searchRead } = vi.hoisted(() => ({ searchRead: vi.fn() }));
vi.mock('../services/model/modelService', () => ({ modelService: { searchRead } }));
const Location = () => <output aria-label="location">{useLocation().pathname}</output>;
const renderPalette = () => render(<MemoryRouter><CommandPalette /><Location /></MemoryRouter>);

describe('CommandPalette', () => {
  beforeEach(() => searchRead.mockReset().mockResolvedValue([]));

  it('opens with Ctrl+K and Cmd+K and closes with Escape', async () => {
    renderPalette();
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    fireEvent.keyDown(window, { key: 'k', ctrlKey: true });
    expect(screen.getByRole('dialog', { name: 'Global Command Palette' })).toBeInTheDocument();
    expect(screen.getByRole('textbox')).toHaveFocus();
    fireEvent.keyDown(window, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    fireEvent.keyDown(window, { key: 'k', metaKey: true });
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('shows service-backed record results', async () => {
    searchRead.mockImplementation(model => model === 'res.partner' ? Promise.resolve([{ id: 7, name: 'Acme' }]) : Promise.resolve([]));
    renderPalette(); fireEvent.keyDown(window, { key: 'k', ctrlKey: true });
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'acme' } });
    await waitFor(() => expect(screen.getByText('Acme')).toBeInTheDocument());
    expect(searchRead).toHaveBeenCalledWith('res.partner', expect.objectContaining({ limit: 5 }));
  });

  it('supports keyboard and click navigation', () => {
    renderPalette(); fireEvent.keyDown(window, { key: 'k', ctrlKey: true });
    const input = screen.getByRole('textbox'); fireEvent.keyDown(input, { key: 'ArrowDown' }); fireEvent.keyDown(input, { key: 'Enter' });
    expect(screen.getByLabelText('location')).toHaveTextContent('/products');
    fireEvent.keyDown(window, { key: 'k', ctrlKey: true });
    fireEvent.click(screen.getByRole('option', { name: /Organisations/ }));
    expect(screen.getByLabelText('location')).toHaveTextContent('/companies');
  });

  it('renders empty and error states', async () => {
    renderPalette(); fireEvent.keyDown(window, { key: 'k', ctrlKey: true });
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'missing' } });
    await waitFor(() => expect(screen.getByText('No results found')).toBeInTheDocument());
    searchRead.mockRejectedValueOnce(new Error('Search unavailable'));
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'failure' } });
    await waitFor(() => expect(screen.getByText('Search unavailable')).toBeInTheDocument());
  });
});
