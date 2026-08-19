// RelayHub 私用版 - Toast 通知上下文

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
} from "react";
import { uid } from "../utils";

type ToastKind = "success" | "error" | "warning" | "info";

interface ToastItem {
  id: string;
  kind: ToastKind;
  msg: string;
}

interface ToastCtx {
  push: (kind: ToastKind, msg: string) => void;
  success: (msg: string) => void;
  error: (msg: string) => void;
  warning: (msg: string) => void;
  info: (msg: string) => void;
}

const Ctx = createContext<ToastCtx | null>(null);

const ICON: Record<ToastKind, string> = {
  success: "OK",
  error: "!",
  warning: "?",
  info: "i",
};

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);

  const remove = useCallback((id: string) => {
    setItems((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const push = useCallback(
    (kind: ToastKind, msg: string) => {
      const id = uid();
      setItems((prev) => [...prev, { id, kind, msg }]);
      // 3.5s 后自动消失
      window.setTimeout(() => remove(id), 3500);
    },
    [remove]
  );

  const value = useMemo<ToastCtx>(
    () => ({
      push,
      success: (m) => push("success", m),
      error: (m) => push("error", m),
      warning: (m) => push("warning", m),
      info: (m) => push("info", m),
    }),
    [push]
  );

  return (
    <Ctx.Provider value={value}>
      {children}
      <div className="toast-wrap" aria-live="polite">
        {items.map((t) => (
          <div key={t.id} className={`toast toast-${t.kind}`}>
            <span className="bar" />
            <span className="ico mono" style={{ fontWeight: 600 }}>
              {ICON[t.kind]}
            </span>
            <span className="msg">{t.msg}</span>
            <span
              className="x"
              role="button"
              tabIndex={0}
              onClick={() => remove(t.id)}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  remove(t.id);
                }
              }}
              aria-label="关闭"
            >
              ×
            </span>
          </div>
        ))}
      </div>
    </Ctx.Provider>
  );
}

export function useToast(): ToastCtx {
  const ctx = useContext(Ctx);
  if (!ctx) throw new Error("useToast 必须在 ToastProvider 内使用");
  return ctx;
}
