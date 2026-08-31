import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { vi } from 'vitest';
import FormView from './FormView';

const { read, write, create } = vi.hoisted(() => ({ read: vi.fn(), write: vi.fn(), create: vi.fn() }));
vi.mock('@/services/model/modelService', () => ({ modelService: { read, write, create } }));
vi.mock('@/fields/FieldWidget', () => ({ default: ({ field, value, onChange }: { field: string; value: unknown; onChange: (value: string) => void }) => (
  <label>{field}<input aria-label={field} value={String(value ?? '')} onChange={event => onChange(event.target.value)} /></label>
) }));

describe('dynamic FormView', () => {
  beforeEach(() => {
    read.mockReset().mockResolvedValue({ id: 4, name: 'Loaded', status: 'draft' });
    write.mockReset().mockResolvedValue(undefined);
    create.mockReset().mockResolvedValue({ id: 5, name: 'Created' });
  });

  it('loads fields and saves edited values', async () => {
    render(<FormView model="res.partner" recordId={4} />);
    const name = await screen.findByRole('textbox', { name: 'name' });
    fireEvent.change(name, { target: { value: 'Edited' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(write).toHaveBeenCalledWith('res.partner', [4], expect.objectContaining({ name: 'Edited' })));
  });

  it('discards edits back to the last loaded or saved values without writing', async () => {
    render(<FormView model="res.partner" recordId={4} />);
    const name = await screen.findByRole('textbox', { name: 'name' });
    fireEvent.change(name, { target: { value: 'Unsaved' } });
    fireEvent.click(screen.getByRole('button', { name: 'Discard' }));
    expect(name).toHaveValue('Loaded');
    expect(write).not.toHaveBeenCalled();
  });

  it('keeps one sticky action bar in the scrolling container and renders status pipeline', async () => {
    render(<FormView model="res.partner" recordId={4} context={{ status_field: 'status', status_values: ['draft', 'done'] }} />);
    await screen.findByRole('textbox', { name: 'name' });
    expect(screen.getByTestId('form-scroll-container')).toHaveStyle({ overflowY: 'auto' });
    expect(screen.getByTestId('form-actions')).toHaveStyle({ position: 'sticky', top: '0px' });
    expect(screen.getAllByTestId('form-actions')).toHaveLength(1);
    expect(screen.getByLabelText('Status pipeline')).toBeInTheDocument();
    expect(screen.getByText('draft')).toBeInTheDocument();
  });
});
