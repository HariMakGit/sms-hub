import { apiFetch } from './client';

export interface TokenResponse {
  access_token: string;
  refresh_token: string;
  expires_in: number;
  token_type: string;
}

export interface ApiKey {
  id: string;
  tenant_id: string;
  user_id: string;
  name: string;
  scopes: string;
  active: boolean;
  expires_at: string | null;
  last_used_at: string | null;
  created_at: string;
}

export interface ApiKeyCreated {
  key: ApiKey;
  raw_key: string;
}

export const login = (email: string, password: string) =>
  apiFetch<TokenResponse>('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  });

export const getApiKeys = () => apiFetch<ApiKey[]>('/api/api-keys');

export const createApiKey = (name: string, scopes: string) =>
  apiFetch<ApiKeyCreated>('/api/api-keys', {
    method: 'POST',
    body: JSON.stringify({ name, scopes }),
  });

export const revokeApiKey = (id: string) =>
  apiFetch<void>(`/api/api-keys/${id}`, { method: 'DELETE' });
