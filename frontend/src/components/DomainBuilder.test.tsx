import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import DomainBuilder from './DomainBuilder';

const addCondition = () =>
  fireEvent.click(screen.getByRole('button', { name: /add condition/i }));

describe('DomainBuilder prefix output', () => {
  it('emits n-1 AND operators first for two conditions', () => {
    const onChange = vi.fn();
    render(<DomainBuilder value="[]" onChange={onChange} fields={['name', 'email']} />);

    addCondition();
    addCondition();

    expect(onChange).toHaveBeenLastCalledWith(
      JSON.stringify(['&', ['name', '=', ''], ['name', '=', '']])
    );
  });

  it('emits n-1 AND operators first for three conditions', () => {
    const onChange = vi.fn();
    render(<DomainBuilder value="[]" onChange={onChange} fields={['name', 'email', 'phone']} />);

    addCondition();
    addCondition();
    addCondition();

    expect(onChange).toHaveBeenLastCalledWith(
      JSON.stringify(['&', '&', ['name', '=', ''], ['name', '=', ''], ['name', '=', '']])
    );
  });

  it('emits one OR per extra condition when the operator is OR', () => {
    const onChange = vi.fn();
    render(<DomainBuilder value="[]" onChange={onChange} fields={['name', 'email']} />);

    addCondition();
    addCondition();
    const logicalSelect = screen
      .getAllByRole('combobox')
      .find((element) => element.textContent === 'AND (&)');
    expect(logicalSelect).toBeDefined();
    fireEvent.mouseDown(logicalSelect as HTMLElement);
    fireEvent.click(screen.getByRole('option', { name: 'OR (|)' }));

    expect(onChange).toHaveBeenLastCalledWith(
      JSON.stringify(['|', ['name', '=', ''], ['name', '=', '']])
    );
  });

  it('reads its own AND prefix output back into conditions', () => {
    const emitted = JSON.stringify([
      '&',
      '&',
      ['name', '=', 'a'],
      ['email', '=', 'b'],
      ['phone', '=', 'c'],
    ]);
    const onChange = vi.fn();
    render(<DomainBuilder value={emitted} onChange={onChange} fields={['name', 'email', 'phone']} />);

    expect(screen.getByDisplayValue('a')).toBeInTheDocument();
    expect(screen.getByDisplayValue('b')).toBeInTheDocument();
    expect(screen.getByDisplayValue('c')).toBeInTheDocument();
    expect(screen.getAllByText('AND')).toHaveLength(2);
    expect(onChange).toHaveBeenLastCalledWith(emitted);
  });

  it('reads an OR prefix expression back into conditions', () => {
    const emitted = JSON.stringify([
      '|',
      '|',
      ['name', '=', 'a'],
      ['email', '=', 'b'],
      ['phone', '=', 'c'],
    ]);
    render(<DomainBuilder value={emitted} onChange={vi.fn()} fields={['name', 'email', 'phone']} />);

    expect(screen.getAllByText('OR')).toHaveLength(2);
    expect(screen.getByDisplayValue('a')).toBeInTheDocument();
  });
});
