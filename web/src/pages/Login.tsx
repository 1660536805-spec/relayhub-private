// RelayHub 私用版 - 登录 / 首次初始化页

import { useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { apiSetup } from "../api";
import { useAuth } from "../auth";
import { useToast } from "../components/Toast";
import { Button, Field, Input } from "../components/ui";
import { copyToClipboard } from "../utils";

interface LocationState {
  from?: { pathname: string };
}

export function LoginPage() {
  const { login } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const toast = useToast();
  const from = (location.state as LocationState | null)?.from?.pathname || "/tokens";

  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [loading, setLoading] = useState(false);
  const [showSetup, setShowSetup] = useState(false);
  const [setupBusy, setSetupBusy] = useState(false);
  // setup 成功后展示的初始凭证
  const [setupCreds, setSetupCreds] = useState<{ username: string; password: string } | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!username.trim() || !password) {
      toast.warning("请输入账号和密码");
      return;
    }
    setLoading(true);
    try {
      await login(username.trim(), password);
      toast.success("登录成功");
      navigate(from, { replace: true });
    } catch (err) {
      const msg = err instanceof Error ? err.message : "登录失败";
      // 凭证错误时展开一键初始化面板
      setShowSetup(true);
      toast.error(msg);
    } finally {
      setLoading(false);
    }
  };

  const runSetup = async () => {
    setSetupBusy(true);
    try {
      const r = await apiSetup();
      if (r.error) {
        // 已初始化：提示用户使用已有账号
        toast.warning(r.error);
        setSetupCreds(null);
        return;
      }
      if (r.username && r.password) {
        setSetupCreds({ username: r.username, password: r.password });
        toast.success("管理员已初始化，请使用初始密码登录");
        // 自动填充便于登录
        setUsername(r.username);
        setPassword(r.password);
      } else {
        toast.info(r.message || "初始化完成");
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "初始化失败");
    } finally {
      setSetupBusy(false);
    }
  };

  return (
    <div className="login-shell">
      <aside className="login-art">
        <div className="grid-bg" />
        <div className="brand">
          <div className="mark">RH</div>
          <div className="name">RelayHub</div>
        </div>
        <div className="pitch">
          <div className="tag">PRIVATE RELAY · SELF-HOSTED</div>
          <h2>私用版大模型 API 中转站</h2>
          <p>
            统一接入 OpenAI 兼容 / Anthropic / Gemini 上游，对下游分发
            sk-relayhub 令牌，并支持 cc-switch 一键部署到 Claude Code、Codex、
            Cursor 等智能体。
          </p>
        </div>
        <div className="meta">
          <span>JWT Admin Auth</span>
          <span>AES-256-GCM Key Vault</span>
          <span>Multi-Protocol Gateway</span>
        </div>
      </aside>

      <div className="login-form-side">
        <form className="login-card" onSubmit={submit}>
          <h1>登录控制台</h1>
          <p className="sub">使用管理员账号进入 RelayHub 后台</p>

          <Field label="账号" required>
            <Input
              autoComplete="username"
              placeholder="admin"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              spellCheck={false}
            />
          </Field>

          <Field label="密码" required>
            <Input
              type="password"
              autoComplete="current-password"
              placeholder="••••••••"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </Field>

          <Button type="submit" variant="primary" loading={loading} style={{ width: "100%", marginTop: 4 }}>
            登 录
          </Button>

          {showSetup ? (
            <div className="alert alert-info mt-md" style={{ flexDirection: "column", alignItems: "stretch" }}>
              <div className="row gap-sm">
                <span className="ico mono">i</span>
                <strong>首次使用？</strong>
              </div>
              <p style={{ fontSize: 12, marginTop: 6, lineHeight: 1.6 }}>
                如果是首次部署且尚未初始化管理员，可点击下方按钮一键初始化。
                后端通常会自动初始化，若返回 "admin already initialized"，请使用部署时输出的账号密码登录。
              </p>

              {setupCreds ? (
                <div className="mt-sm" style={{ display: "flex", flexDirection: "column", gap: 8 }}>
                  <div className="valuebox">
                    账号：{setupCreds.username}
                    <br />
                    密码：{setupCreds.password}
                  </div>
                  <div className="row gap-sm">
                    <Button size="sm" variant="ghost" onClick={() => copyToClipboard(setupCreds.password)}>
                      复制密码
                    </Button>
                    <span className="muted">请妥善保存，关闭后不再显示</span>
                  </div>
                </div>
              ) : (
                <Button size="sm" variant="primary" loading={setupBusy} onClick={runSetup} style={{ marginTop: 8 }}>
                  一键初始化管理员
                </Button>
              )}
            </div>
          ) : null}

          <div className="muted mt-md" style={{ textAlign: "center" }}>
            RelayHub Private · 仅限本地授权访问
          </div>
        </form>
      </div>
    </div>
  );
}
