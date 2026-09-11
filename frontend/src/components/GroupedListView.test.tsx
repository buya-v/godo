import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';

const { readGroupMock, searchReadMock } = vi.hoisted(() => ({
  readGroupMock: vi.fn(),
  searchReadMock: vi.fn(),
}));

vi.mock('../services/api', () => ({
  default: {
    readGroup: readGroupMock,
    searchRead: searchReadMock,
  },
}));

import GroupedListView from './GroupedListView';

const columns = [{ id: 'name', label: 'Name' }];

// read_group answers in the reference's shape: a many2one key is Odoo's
// [id, display_name] pair, an empty group of any type is False, the count is
// keyed "<groupBy>_count", and each row carries the __domain that fetches it.
describe('GroupedListView with Odoo-shaped read_group rows', () => {
  beforeEach(() => {
    readGroupMock.mockReset();
    searchReadMock.mockReset();
    searchReadMock.mockResolvedValue({ records: [], count: 0 });
  });

  it('labels a many2one group with its display name and an empty group as (None)', async () => {
    readGroupMock.mockResolvedValue({
      groups: [
        { partner_id: [7, 'Acme'], partner_id_count: 2, __domain: [['partner_id', '=', 7]] },
        { partner_id: false, partner_id_count: 1, __domain: [['partner_id', '=', false]] },
      ],
    });

    render(
      <GroupedListView title="" columns={columns} model="sale.order" groupBy="partner_id" groupByType="many2one" />,
    );

    expect(await screen.findByText('Acme')).toBeInTheDocument();
    expect(screen.getByText('(None)')).toBeInTheDocument();
    expect(screen.queryByText('7,Acme')).not.toBeInTheDocument();
    expect(screen.queryByText('No')).not.toBeInTheDocument();
  });

  it('keeps Yes/No labels for a boolean group', async () => {
    readGroupMock.mockResolvedValue({
      groups: [
        { active: true, active_count: 3, __domain: [['active', '=', true]] },
        { active: false, active_count: 1, __domain: [['active', '=', false]] },
      ],
    });

    render(<GroupedListView title="" columns={columns} model="res.partner" groupBy="active" groupByType="boolean" />);

    expect(await screen.findByText('Yes')).toBeInTheDocument();
    expect(screen.getByText('No')).toBeInTheDocument();
  });

  it("fetches a group's records with the __domain read_group returned for it", async () => {
    const groupDomain = ['&', ['state', '=', 'sale'], ['partner_id', '=', 7]];
    readGroupMock.mockResolvedValue({
      groups: [{ partner_id: [7, 'Acme'], partner_id_count: 2, __domain: groupDomain }],
    });

    render(
      <GroupedListView
        title=""
        columns={columns}
        model="sale.order"
        domain={[['state', '=', 'sale']]}
        groupBy="partner_id"
        groupByType="many2one"
      />,
    );

    fireEvent.click(await screen.findByText('Acme'));

    await waitFor(() => expect(searchReadMock).toHaveBeenCalledTimes(1));
    expect(searchReadMock.mock.calls[0][1].domain).toEqual(groupDomain);
  });
});
