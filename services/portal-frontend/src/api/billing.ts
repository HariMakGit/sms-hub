import { apiFetch } from './client';

export interface Balance {
  tenant_id: string;
  balance: number;
  currency: string;
  credit_limit: number;
  updated_at: string;
}

export interface BillingRecord {
  id: string;
  tenant_id: string;
  message_uuid: string;
  source_addr: string;
  destination_addr: string;
  carrier_id: string;
  rate: number;
  currency: string;
  status: string;
  created_at: string;
}

export interface BillingRecordsResponse {
  items: BillingRecord[];
  total: number;
  page: number;
  page_size: number;
}

export const getBalance = () => apiFetch<Balance>('/api/balances/me');

export const topUp = (amount: number, currency: string) =>
  apiFetch<Balance>('/api/balances/top-up', {
    method: 'POST',
    body: JSON.stringify({ amount, currency }),
  });

export const getBillingRecords = (page = 1, pageSize = 20) =>
  apiFetch<BillingRecordsResponse>(
    `/api/billing-records?page=${page}&page_size=${pageSize}`
  );
