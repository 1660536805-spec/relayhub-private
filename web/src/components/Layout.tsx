// RelayHub 私用版 - 主布局：侧边栏 + 顶栏 + 路由出口

import { useMemo } from "react";
import { NavLink, Outlet, useLocation } from "react-router-dom";
import { useAuth } from "../auth";
import { Button } from "./ui";

interface NavItem {
  to: string;
  label: string;
  glyph: string;
}

const NAV: { group: string; items: NavItem[] }[] = [
  {
    group: "运营",
    items: [
      { to: "/dashboard", label: "看板", glyph: "▤" },
      { to: "/channels", label: "渠道", glyph: "⇄" },
      { to: "/tokens", label: "令牌", glyph: "⚿" },
      { to: "/logs", label: "日志", glyph: "≡" },
    ],
  },
  {
    group: "集成",
    items: [
      { to: "/ccswitch", label: "cc-switch 部署", glyph: "⚡" },
      { to: "/chat", label: "聊天 Playground", glyph: "💬" },
    ],
  },
  {
    group: "系统",
    items: [{ to: "/settings", label: "设置", glyph: "⚙" }],
  },
];

export function Layout() {
  const { user, logout } = useAuth();
  const location = useLocation();

  // 当前页标题（用于面包屑）
  const current = useMemo(() => {
    for (const g of NAV) {
      for (const it of g.items) {
        if (location.pathname.startsWith(it.to)) {
          return `RelayHub / ${it.label}`;
        }
      }
    }
    return "RelayHub";
  }, [location.pathname]);

  const initial = (user || "?").slice(0, 1).toUpperCase();

  return (
    <div className="app-shell">
      <div className="app-logo">
        <div className="mark">RH</div>
        <div>
          <div className="name">RelayHub</div>
          <div className="ver">private v1</div>
        </div>
      </div>

      <header className="app-header">
        <div className="crumb">
          <b>{current}</b>
        </div>
        <div className="user">
          <div className="avatar">{initial}</div>
          <span className="mono" style={{ fontSize: 13 }}>
            {user || "—"}
          </span>
          <Button variant="ghost" size="sm" onClick={logout}>
            退出
          </Button>
        </div>
      </header>

      <nav className="app-sidebar">
        {NAV.map((g) => (
          <div key={g.group}>
            <div className="nav-group">{g.group}</div>
            {g.items.map((it) => (
              <NavLink
                key={it.to}
                to={it.to}
                className={({ isActive }) =>
                  "nav-item" + (isActive ? " active" : "")
                }
              >
                <span className="glyph">{it.glyph}</span>
                <span>{it.label}</span>
              </NavLink>
            ))}
          </div>
        ))}
      </nav>

      <main className="app-main">
        <Outlet />
      </main>
    </div>
  );
}
