// frontend/src/fields/FieldWidget.test.tsx
import React from 'react';
import { render, screen, fireEvent } from '@testing-library/react';
import FieldWidget from './FieldWidget';

describe('FieldWidget', () => {
  test('renders input field with borderless-on-rest aesthetic', () => {
    render(<FieldWidget />);
    const inputElement = screen.getByRole('textbox');
    expect(inputElement).toHaveClass('borderless-on-rest');
  });

  test('renders input field with focus state', () => {
    render(<FieldWidget />);
    const inputElement = screen.getByRole('textbox');
    fireEvent.focus(inputElement);
    expect(inputElement).toHaveClass('focus');
  });
});
