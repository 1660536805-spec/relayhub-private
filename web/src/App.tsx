// RelayHub 私用版 - 路由配置

import { Navigate, Route, Routes, useLocation } from "react-router-dom";
import { AuthProvider, useAuth } from "./auth";
import { ToastProvider } from "./components/Toast";
import { Layout } from "./components/Layout";
import { Loading } from "./components/ui";
import { LoginPage } from "./pages/Login";
import { DashboardPage } from "./pages/Dashboard";
import { ChannelsPage } from "./pages/Channels";
import { TokensPage } from "./pages/Tokens";
import { LogsPage } from "./pages/Logs";
import { CCSwitchPage } from "./pages/CCSwitch";
import { ChatPage } from "./pages/Chat";
import { SettingsPage } from "./pages/Settings";

/** 受保护路由：未登录跳转登录页；校验期间显示加载 */
function ProtectedRoute({ children }: { children: React.ReactNode }) {
  const { user, ready } = useAuth();
  const location = useLocation();
  if (!ready) {
    return <Loading text="正在校验登录状态..." />;
  }
  if (!user) {
    return <Navigate to="/login" replace state={{ from: location }} />;
  }
  return <>{children}</>;
}

export default function App() {
  return (
    <AuthProvider>
      <ToastProvider>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route
            element={
              <ProtectedRoute>
                <Layout />
              </ProtectedRoute>
            }
          >
            {/* 默认跳转到 keys（令牌管理），与主流中转站体验一致 */}
            <Route index element={<Navigate to="/tokens" replace />} />
            <Route path="/dashboard" element={<DashboardPage />} />
            <Route path="/channels" element={<ChannelsPage />} />
            <Route path="/tokens" element={<TokensPage />} />
            <Route path="/logs" element={<LogsPage />} />
            <Route path="/ccswitch" element={<CCSwitchPage />} />
            <Route path="/chat" element={<ChatPage />} />
            <Route path="/settings" element={<SettingsPage />} />
          </Route>
          <Route path="*" element={<Navigate to="/tokens" replace />} />
        </Routes>
      </ToastProvider>
    </AuthProvider>
  );
}
