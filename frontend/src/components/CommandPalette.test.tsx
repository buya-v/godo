// frontend/src/components/CommandPalette.test.tsx
import React from 'react';
import { render, fireEvent, screen } from '@testing-library/react';
import CommandPalette from './CommandPalette';

describe('CommandPalette', () => {
  it('renders the Command Palette component', () => {
    render(<CommandPalette />);
    expect(screen.getByText('Global Command Palette')).toBeInTheDocument();
  });

  it('opens the Command Palette when the shortcut is pressed', () => {
    render(<CommandPalette />);
    fireEvent.keyDown(document, { key: 'k', metaKey: true });
    expect(screen.getByText('Search commands...')).toBeInTheDocument();
  });

  it('closes the Command Palette when the escape key is pressed', () => {
    render(<CommandPalette />);
    fireEvent.keyDown(document, { key: 'k', metaKey: true });
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.queryByText('Search commands...')).not.toBeInTheDocument();
  });

  it('displays a list of commands when searched', () => {
    render(<CommandPalette />);
    fireEvent.keyDown(document, { key: 'k', metaKey: true });
    fireEvent.change(screen.getByPlaceholderText('Search commands...'), { target: { value: 'fix' } });
    expect(screen.getByText('Fix bug')).toBeInTheDocument();
  });

  it('executes a command when selected', () => {
    render(<CommandPalette />);
    fireEvent.keyDown(document, { key: 'k', metaKey: true });
    fireEvent.change(screen.getByPlaceholderText('Search commands...'), { target: { value: 'fix' } });
    fireEvent.click(screen.getByText('Fix bug'));
    expect(screen.getByText('Executing fix bug command')).toBeInTheDocument();
  });
});
