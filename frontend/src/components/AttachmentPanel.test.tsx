import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';

vi.mock('../services/api', () => ({
  default: {
    listAttachments: vi.fn(),
    uploadAttachment: vi.fn(),
    downloadAttachment: vi.fn(),
    deleteAttachment: vi.fn(),
  },
}));

import apiClient from '../services/api';
import AttachmentPanel from './AttachmentPanel';

const mockedApi = apiClient as unknown as {
  listAttachments: ReturnType<typeof vi.fn>;
  uploadAttachment: ReturnType<typeof vi.fn>;
  downloadAttachment: ReturnType<typeof vi.fn>;
  deleteAttachment: ReturnType<typeof vi.fn>;
};

describe('AttachmentPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('renders attachments returned by the API', async () => {
    mockedApi.listAttachments.mockResolvedValue({
      model: 'res.partner',
      res_id: 1,
      count: 1,
      records: [
        { id: 10, name: 'invoice.pdf', type: 'binary', file_size: 2048, mimetype: 'application/pdf' },
      ],
    });

    render(<AttachmentPanel model="res.partner" recordId={1} />);

    expect(await screen.findByText('invoice.pdf')).toBeInTheDocument();
    expect(screen.getByText(/2.0 KB/)).toBeInTheDocument();
    expect(mockedApi.listAttachments).toHaveBeenCalledWith('res.partner', 1);
  });

  it('shows an empty state when no attachments exist', async () => {
    mockedApi.listAttachments.mockResolvedValue({
      model: 'res.partner',
      res_id: 1,
      count: 0,
      records: [],
    });

    render(<AttachmentPanel model="res.partner" recordId={1} />);

    expect(await screen.findByText('No attachments')).toBeInTheDocument();
  });

  it('uploads a file and refreshes the list', async () => {
    mockedApi.listAttachments.mockResolvedValue({
      model: 'res.partner',
      res_id: 1,
      count: 0,
      records: [],
    });
    mockedApi.uploadAttachment.mockResolvedValue({ id: 11, name: 'note.txt' });

    render(<AttachmentPanel model="res.partner" recordId={1} />);
    await screen.findByText('No attachments');

    const file = new File(['hello'], 'note.txt', { type: 'text/plain' });
    const input = screen.getByTestId('attachment-file-input');
    fireEvent.change(input, { target: { files: [file] } });

    await waitFor(() => {
      expect(mockedApi.uploadAttachment).toHaveBeenCalledWith('res.partner', 1, file);
    });
  });

  it('deletes an attachment and refreshes the list', async () => {
    mockedApi.listAttachments.mockResolvedValue({
      model: 'res.partner',
      res_id: 1,
      count: 1,
      records: [
        { id: 10, name: 'invoice.pdf', type: 'binary', file_size: 2048, mimetype: 'application/pdf' },
      ],
    });
    mockedApi.deleteAttachment.mockResolvedValue(undefined);

    render(<AttachmentPanel model="res.partner" recordId={1} />);
    const deleteButton = await screen.findByLabelText('Delete invoice.pdf');
    fireEvent.click(deleteButton);

    await waitFor(() => {
      expect(mockedApi.deleteAttachment).toHaveBeenCalledWith(10);
    });
  });
});
