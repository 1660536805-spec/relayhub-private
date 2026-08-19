// RelayHub 私用版 - HTTP 客户端（基于原生 fetch）
// 不引入 axios；统一处理鉴权、错误、401 自动登出

import type {
  Adapter,
  Channel,
  CcSwitchProfile,
  CreateIdResp,
  CreateTokenResp,
  LogEntry,
  Stats,
  SetupResp,
  Token,
} from "./types";
import { authHeaders, clearToken, makeError } from "./utils";

/** 401 时派发的事件，AuthProvider 监听后跳转登录 */
export const AUTH_EXPIRED_EVENT = "relayhub:auth-expired";

/** 通用请求：自动注入 token、解析 JSON、抛出带状态码的 Error */
async function request<T>(
  path: string,
  options: { method?: string; body?: unknown; signal?: AbortSignal } = {}
): Promise<T> {
  const { method = "GET", body, signal } = options;
  const init: RequestInit = {
    method,
    headers: authHeaders(),
    signal,
  };
  if (body !== undefined) {
    init.body = JSON.stringify(body);
  }
  let resp: Response;
  try {
    resp = await fetch(path, init);
  } catch (e) {
    throw makeError(0, "网络请求失败：" + (e instanceof Error ? e.message : "未知错误"));
  }

  // 尝试解析 JSON（部分接口可能返回空体）
  let payload: unknown = null;
  const ctype = resp.headers.get("content-type") || "";
  if (ctype.includes("application/json")) {
    try {
      payload = await resp.json();
    } catch {
      payload = null;
    }
  }

  if (!resp.ok) {
    // 401：清 token 并派发事件，由 AuthProvider 跳转登录
    if (resp.status === 401) {
      clearToken();
      window.dispatchEvent(new CustomEvent(AUTH_EXPIRED_EVENT));
    }
    const msg =
      (payload && typeof payload === "object" && "error" in payload
        ? String((payload as { error: unknown }).error)
        : `请求失败 (${resp.status})`) || `请求失败 (${resp.status})`;
    throw makeError(resp.status, msg);
  }

  // 后端列表接口统一返回 {data: [...]}，这里做透明展开
  if (
    payload &&
    typeof payload === "object" &&
    "data" in payload &&
    method === "GET"
  ) {
    return (payload as { data: T }).data as T;
  }
  return payload as T;
}

// ============ Auth ============
export const apiLogin = (username: string, password: string) =>
  request<{ token: string; username: string }>("/api/auth/login", {
    method: "POST",
    body: { username, password },
  });

export const apiSetup = () =>
  request<SetupResp>("/api/auth/setup", { method: "POST" });

export const apiMe = () =>
  request<{ username: string }>("/api/auth/me");

// ============ Channels ============
export const apiListChannels = () => request<Channel[]>("/api/channels");

export const apiCreateChannel = (body: {
  name: string;
  type: string;
  base_url: string;
  api_key: string;
  models: string;
  weight: number;
  priority: number;
  model_mapping: string;
}) => request<CreateIdResp>("/api/channels", { method: "POST", body });

export const apiUpdateChannel = (
  id: number,
  body: Record<string, unknown>
) =>
  request<{ ok: boolean }>(`/api/channels/${id}`, {
    method: "PUT",
    body,
  });

export const apiDeleteChannel = (id: number) =>
  request<{ ok: boolean }>(`/api/channels/${id}`, { method: "DELETE" });

export const apiResetChannel = (id: number) =>
  request<{ ok: boolean }>(`/api/channels/${id}/reset`, { method: "POST" });

// ============ Tokens ============
export const apiListTokens = () => request<Token[]>("/api/tokens");

export const apiCreateToken = (body: {
  name: string;
  quota: number;
  models_allowed: string;
  ip_whitelist: string;
  expires_at?: string | null;
}) => request<CreateTokenResp>("/api/tokens", { method: "POST", body });

export const apiUpdateToken = (id: number, body: Record<string, unknown>) =>
  request<{ ok: boolean }>(`/api/tokens/${id}`, { method: "PUT", body });

export const apiDeleteToken = (id: number) =>
  request<{ ok: boolean }>(`/api/tokens/${id}`, { method: "DELETE" });

// ============ Logs / Stats ============
export const apiListLogs = (limit = 50, offset = 0) =>
  request<LogEntry[]>(`/api/logs?limit=${limit}&offset=${offset}`);

export const apiStats = () => request<Stats>("/api/stats");

// ============ cc-switch ============
export const apiAdapters = () =>
  request<Adapter[]>("/api/ccswitch/adapters");

// 所有可用模型（聚合所有渠道，供前端勾选）
export const apiAllModels = () =>
  request<{ id: string; channel: string }[]>("/api/all-models");

export const apiListCCProfiles = () =>
  request<CcSwitchProfile[]>("/api/ccswitch/profiles");

export const apiCreateCCProfile = (body: {
  token_id: number;
  name: string;
  target_app: string;
  models: string;
  default_model: string;
  ttl_minutes: number;
  api_key: string; // 明文令牌 key，由用户在创建令牌时保存
}) => request<{ id: number; link: string; expires_at: string; default_model: string }>(
  "/api/ccswitch/profiles",
  { method: "POST", body }
);

// ============ Health ============
export const apiHealthz = async (): Promise<{ status: string }> => {
  const r = await fetch("/healthz");
  if (!r.ok) {
    throw makeError(r.status, `健康检查失败 (${r.status})`);
  }
  return (await r.json()) as { status: string };
};
