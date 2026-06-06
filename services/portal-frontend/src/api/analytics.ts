import { apiFetch } from './client';

export interface AnalyticsSummary {
  total: number;
  delivered: number;
  failed: number;
  submitted: number;
  delivery_rate: number;
}

export interface TrafficPoint {
  bucket_start_ms: number;
  count: number;
  delivered: number;
  failed: number;
}

export interface CarrierStat {
  carrier_id: string;
  count: number;
  delivered: number;
  failed: number;
}

export type TrafficBucket = 'hour' | 'day' | 'week';

export const getSummary = (tenantId: string, fromMs?: number, toMs?: number) => {
  const params = new URLSearchParams({ tenant_id: tenantId });
  if (fromMs) params.set('from_ms', String(fromMs));
  if (toMs) params.set('to_ms', String(toMs));
  return apiFetch<AnalyticsSummary>(`/api/analytics/summary?${params}`);
};

export const getTraffic = (
  tenantId: string,
  bucket: TrafficBucket = 'hour',
  fromMs?: number,
  toMs?: number,
) => {
  const params = new URLSearchParams({ tenant_id: tenantId, bucket });
  if (fromMs) params.set('from_ms', String(fromMs));
  if (toMs) params.set('to_ms', String(toMs));
  return apiFetch<TrafficPoint[]>(`/api/analytics/traffic?${params}`);
};

export const getCarrierStats = (tenantId: string, fromMs?: number, toMs?: number) => {
  const params = new URLSearchParams({ tenant_id: tenantId });
  if (fromMs) params.set('from_ms', String(fromMs));
  if (toMs) params.set('to_ms', String(toMs));
  return apiFetch<CarrierStat[]>(`/api/analytics/carriers?${params}`);
};
