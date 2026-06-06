import { create } from 'zustand';
import { persist } from 'zustand/middleware';

interface AuthState {
  token: string | null;
  tenantId: string | null;
  email: string | null;
  role: string | null;
  setAuth: (token: string, tenantId: string, email: string, role: string) => void;
  clearAuth: () => void;
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      token: null,
      tenantId: null,
      email: null,
      role: null,
      setAuth: (token, tenantId, email, role) => set({ token, tenantId, email, role }),
      clearAuth: () => set({ token: null, tenantId: null, email: null, role: null }),
    }),
    { name: 'smshub-auth' }
  )
);

export function parseJwtClaims(token: string): { tenant_id: string; email: string; role: string } {
  const payload = JSON.parse(
    atob(token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/'))
  );
  return { tenant_id: payload.tenant_id, email: payload.email, role: payload.role };
}
