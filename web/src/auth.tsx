// RelayHub 私用版 - 鉴权上下文
// token 仅存 localStorage；启动时校验；401 自动登出并跳转登录

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useNavigate } from "react-router-dom";
import { apiLogin, apiMe, AUTH_EXPIRED_EVENT } from "./api";
import {
  clearToken,
  getToken,
  getUser,
  setToken,
  setUser as persistUser,
} from "./utils";

interface AuthState {
  user: string | null;
  ready: boolean; // 初始校验完成
  login: (username: string, password: string) => Promise<void>;
  logout: () => void;
}

const Ctx = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<string | null>(getUser());
  const [ready, setReady] = useState(false);
  const navigate = useNavigate();
  const navigateRef = useRef(navigate);
  navigateRef.current = navigate;

  // 启动时若有 token，调用 /api/auth/me 校验有效性
  useEffect(() => {
    let cancelled = false;
    const token = getToken();
    if (!token) {
      setReady(true);
      return;
    }
    apiMe()
      .then((r) => {
        if (cancelled) return;
        setUser(r.username || getUser());
        persistUser(r.username || "");
      })
      .catch(() => {
        if (cancelled) return;
        clearToken();
        setUser(null);
      })
      .finally(() => {
        if (!cancelled) setReady(true);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  // 监听 401 事件，清空并跳转登录
  useEffect(() => {
    const handler = () => {
      clearToken();
      setUser(null);
      navigateRef.current("/login", { replace: true });
    };
    window.addEventListener(AUTH_EXPIRED_EVENT, handler);
    return () => window.removeEventListener(AUTH_EXPIRED_EVENT, handler);
  }, []);

  const login = useCallback(async (username: string, password: string) => {
    const r = await apiLogin(username, password);
    setToken(r.token);
    persistUser(r.username);
    setUser(r.username);
  }, []);

  const logout = useCallback(() => {
    clearToken();
    setUser(null);
    navigateRef.current("/login", { replace: true });
  }, [navigate]);

  const value = useMemo(
    () => ({ user, ready, login, logout }),
    [user, ready, login, logout]
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthState {
  const ctx = useContext(Ctx);
  if (!ctx) throw new Error("useAuth 必须在 AuthProvider 内使用");
  return ctx;
}
