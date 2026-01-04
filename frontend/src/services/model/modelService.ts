import { apiClient } from '../api';

// Note: The Record and Domain interfaces are illustrative.
// In a real app, these would be more strongly typed based on model schemas.
export interface Domain {
  [key: string]: any;
}

export interface ModelRecord {
  id: number;
  [key: string]: any;
}

export interface SearchReadParams {
  domain?: any[];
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

  async callMethod(model: string, method: string, _args: any[] = [], _kwargs: Partial<ModelRecord> = {}): Promise<any> {
    // The main apiClient does not have a 'callMethod' equivalent.
    // This would need to be added to the apiClient and backend router if needed.
    console.error(`Error: callMethod for ${model}.${method} is not implemented.`);
    throw new Error(`Method ${method} not implemented on model ${model}`);
  }

  async search(model: string, domain: any[], limit?: number, offset?: number): Promise<number[]> {
    const response = await this.client.searchRead<ModelRecord>(model, {
      domain,
      limit,
      offset,
      fields: ['id'],
    });
    return response.records.map(r => r.id);
  }

  async count(model: string, domain: any[]): Promise<number> {
    const response = await this.client.searchRead<ModelRecord>(model, {
      domain,
      limit: 1, // We only need the count, not the records
      fields: ['id'],
    });
    return response.count || 0;
  }
}

export const modelService = new ModelService();

