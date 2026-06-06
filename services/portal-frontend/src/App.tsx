import { Routes, Route, Navigate } from 'react-router-dom';
import LoginPage from './pages/LoginPage';
import ProtectedRoute from './components/ProtectedRoute';
import DashboardPage from './pages/DashboardPage';
import SendMessagePage from './pages/SendMessagePage';
import MessageLogPage from './pages/MessageLogPage';
import MessagesPage from './pages/MessagesPage';
import BalancePage from './pages/BalancePage';
import ApiKeysPage from './pages/ApiKeysPage';

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route element={<ProtectedRoute />}>
        <Route path="/"             element={<Navigate to="/dashboard" replace />} />
        <Route path="/dashboard"    element={<DashboardPage />} />
        <Route path="/send"         element={<SendMessagePage />} />
        <Route path="/message-log"  element={<MessageLogPage />} />
        {/* Phase 1 pages kept for backwards compat */}
        <Route path="/messages"     element={<MessagesPage />} />
        <Route path="/balance"      element={<BalancePage />} />
        <Route path="/api-keys"     element={<ApiKeysPage />} />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
