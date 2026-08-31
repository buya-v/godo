// frontend/src/fields/FieldWidget.test.tsx
import { render, screen, fireEvent } from '@testing-library/react';
import { vi } from 'vitest';
import FieldWidget from './FieldWidget';

describe('FieldWidget', () => {
  test('renders a usable borderless field', () => {
    const onChange = vi.fn();
    render(<FieldWidget model="res.partner" field="Name" value="Ada" onChange={onChange} />);
    const inputElement = screen.getByRole('textbox');
    const generatedCss = Array.from(document.styleSheets)
      .flatMap((sheet) => Array.from(sheet.cssRules))
      .map((rule) => rule.cssText)
      .join(' ');
    expect(generatedCss).toContain('border-color: transparent');
    fireEvent.change(inputElement, { target: { value: 'Grace' } });
    expect(onChange).toHaveBeenCalledWith('Grace');
  });

  test('exposes error and readonly state', () => {
    render(<FieldWidget model="res.partner" field="Name" value="" onChange={vi.fn()} error helperText="Required" readonly />);
    const inputElement = screen.getByRole('textbox');
    expect(inputElement).toBeDisabled();
    expect(inputElement).toHaveAttribute('aria-invalid', 'true');
    expect(screen.getByText('Required')).toBeInTheDocument();
  });
});
