import { apiClient } from '../api';
import { Domain, ModelRecord } from '../../types';

// Re-export types for backward compatibility
export type { Domain, ModelRecord } from '../../types';

export interface SearchReadParams {
  domain?: Domain;
  fields?: string[];
  limit?: number;
  offset?: number;
  order?: string;
}

export class ModelService {
  // Use the main apiClient instance
  private client = apiClient;

  async searchRead(model: string, params: SearchReadParams = {}): Promise<ModelRecord[]> {
    const response = await this.client.searchRead<ModelRecord>(model, params);
    return response.records || [];
  }

  async searchReadWithCount(model: string, params: SearchReadParams = {}): Promise<{ records: ModelRecord[]; count: number }> {
    const response = await this.client.searchRead<ModelRecord>(model, params);
    return {
      records: response.records || [],
      count: response.count || response.records.length,
    };
  }

  async read(model: string, id: number, _fields?: string[]): Promise<ModelRecord> {
    // The main apiClient 'read' doesn't use a 'fields' param in the same way,
    // but we keep it for API consistency for now. It can be added to the apiClient later.
    const response = await this.client.read<ModelRecord>(model, id);
    return response.record;
  }

  async create(model: string, values: Omit<ModelRecord, 'id'>): Promise<ModelRecord> {
    const response = await this.client.create<ModelRecord>(model, values);
    return response.record;
  }

  async write(model: string, ids: number[], values: Omit<ModelRecord, 'id'>): Promise<void> {
    // This is a bulk update. The main client has a helper for this.
    await this.client.bulkUpdate(model, ids, values);
  }

  async unlink(model: string, ids: number[]): Promise<void> {
    // The main client only supports single deletion, so we loop.
    // This is inefficient but works with the current apiClient.
    // A bulk delete endpoint would be a future improvement.
    const promises = ids.map(id => this.client.delete(model, id));
    await Promise.all(promises);
  }

  async callMethod(model: string, method: string, _args: unknown[] = [], _kwargs: Partial<ModelRecord> = {}): Promise<unknown> {
    // The main apiClient does not have a 'callMethod' equivalent.
    // This would need to be added to the apiClient and backend router if needed.
    console.error(`Error: callMethod for ${model}.${method} is not implemented.`);
    throw new Error(`Method ${method} not implemented on model ${model}`);
  }

  async search(model: string, domain: Domain, limit?: number, offset?: number): Promise<number[]> {
    const response = await this.client.searchRead<ModelRecord>(model, {
      domain,
      limit,
      offset,
      fields: ['id'],
    });
    return response.records.map(r => r.id);
  }

  async count(model: string, domain: Domain): Promise<number> {
    const response = await this.client.searchRead<ModelRecord>(model, {
      domain,
      limit: 1, // We only need the count, not the records
      fields: ['id'],
    });
    return response.count || 0;
  }

  async readGroup(model: string, params: {
    domain?: Domain;
    group_by: string[];
    aggregates?: Record<string, string>;
    order?: string;
    limit?: number;
    offset?: number;
  }) {
    return this.client.readGroup(model, params);
  }
}

export const modelService = new ModelService();
