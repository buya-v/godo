import { apiClient } from '../api/client'

export interface Domain {
  [key: string]: any
}

export interface Record {
  id: number
  [key: string]: any
}

export interface SearchReadParams {
  domain?: Domain
  fields?: string[]
  limit?: number
  offset?: number
  order?: string
}

export class ModelService {
  private client = apiClient

  async searchRead(model: string, params: SearchReadParams = {}): Promise<Record[]> {
    const response = await this.client.post<{ records: Record[] }>(
      `/${model}/search_read`,
      params
    )
    return response.records || []
  }

  async read(model: string, id: number, fields?: string[]): Promise<Record> {
    const response = await this.client.get<Record>(
      `/${model}/${id}`,
      { params: { fields } }
    )
    return response
  }

  async create(model: string, values: Record): Promise<Record> {
    const response = await this.client.post<Record>(`/${model}`, values)
    return response
  }

  async write(model: string, ids: number[], values: Record): Promise<void> {
    await this.client.put(`/${model}`, { ids, values })
  }

  async unlink(model: string, ids: number[]): Promise<void> {
    await this.client.delete(`/${model}`, { data: { ids } })
  }

  async callMethod(model: string, method: string, args: any[] = [], kwargs: Record = {}): Promise<any> {
    const response = await this.client.post(
      `/${model}/call_kw/${method}`,
      { args, kwargs }
    )
    return response
  }

  async search(model: string, domain: Domain, limit?: number, offset?: number): Promise<number[]> {
    const response = await this.client.post<{ ids: number[] }>(
      `/${model}/search_read`,
      { domain, limit, offset, fields: ['id'] }
    )
    return response.ids || []
  }

  async count(model: string, domain: Domain): Promise<number> {
    const response = await this.client.post<{ count: number }>(
      `/${model}/search_read`,
      { domain, limit: 0 }
    )
    return response.count || 0
  }
}

export const modelService = new ModelService()

