import { Navigate, Outlet } from 'react-router-dom';
import { useAuthStore } from '../store/authStore';
import AppLayout from './AppLayout';

export default function ProtectedRoute() {
  const token = useAuthStore((s) => s.token);
  if (!token) return <Navigate to="/login" replace />;
  return (
    <AppLayout>
      <Outlet />
    </AppLayout>
  );
}
