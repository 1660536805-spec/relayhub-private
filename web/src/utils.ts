// RelayHub 私用版 - 工具函数

import type { ApiError } from "./types";

/** localStorage 中保存 JWT 的键名 */
export const TOKEN_KEY = "relayhub_token";
export const USER_KEY = "relayhub_user";

/** 读取 token（仅在需要时调用，避免泄露到控制台） */
export function getToken(): string | null {
  try {
    return localStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

export function setToken(token: string): void {
  try {
    localStorage.setItem(TOKEN_KEY, token);
  } catch {
    /* 忽略存储异常 */
  }
}

export function clearToken(): void {
  try {
    localStorage.removeItem(TOKEN_KEY);
    localStorage.removeItem(USER_KEY);
  } catch {
    /* 忽略 */
  }
}

export function setUser(username: string): void {
  try {
    localStorage.setItem(USER_KEY, username);
  } catch {
    /* 忽略 */
  }
}

export function getUser(): string | null {
  try {
    return localStorage.getItem(USER_KEY);
  } catch {
    return null;
  }
}

/** 构造带鉴权头的 fetch 选项 */
export function authHeaders(): Record<string, string> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
  };
  const token = getToken();
  if (token) {
    headers["Authorization"] = "Bearer " + token;
  }
  return headers;
}

/** 抛出包含状态码的 Error */
export function makeError(status: number, message: string): ApiError {
  const err = new Error(message) as ApiError;
  err.status = status;
  return err;
}

/** 复制文本到剪贴板，带回退方案 */
export async function copyToClipboard(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    /* 继续走回退 */
  }
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    ta.style.pointerEvents = "none";
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

/** 格式化时间戳为本地时间 */
export function fmtTime(s?: string | null): string {
  if (!s) return "-";
  const d = new Date(s);
  if (isNaN(d.getTime())) return s;
  const pad = (n: number) => n.toString().padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(
    d.getHours()
  )}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/** 格式化为日期 */
export function fmtDate(s?: string | null): string {
  if (!s) return "-";
  const d = new Date(s);
  if (isNaN(d.getTime())) return s;
  const pad = (n: number) => n.toString().padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** 距离现在的相对时间 */
export function relTime(s?: string | null): string {
  if (!s) return "-";
  const d = new Date(s);
  if (isNaN(d.getTime())) return s;
  const diff = d.getTime() - Date.now();
  const abs = Math.abs(diff);
  const future = diff > 0;
  const sec = Math.floor(abs / 1000);
  if (sec < 60) return future ? `${sec}s 后` : `${sec}s 前`;
  const min = Math.floor(sec / 60);
  if (min < 60) return future ? `${min}m 后` : `${min}m 前`;
  const hr = Math.floor(min / 60);
  if (hr < 24) return future ? `${hr}h 后` : `${hr}h 前`;
  const day = Math.floor(hr / 24);
  return future ? `${day}d 后` : `${day}d 前`;
}

/** 美元成本格式化 */
export function fmtUSD(n: number): string {
  if (n === undefined || n === null || isNaN(n)) return "$0.0000";
  if (n === 0) return "$0.0000";
  if (n < 0.01) return "$" + n.toFixed(6);
  if (n < 1) return "$" + n.toFixed(4);
  return "$" + n.toFixed(2);
}

/** 千分位数字 */
export function fmtNum(n: number): string {
  if (n === undefined || n === null || isNaN(n)) return "0";
  return n.toLocaleString("en-US");
}

/** 百分比 */
export function fmtPct(n: number): string {
  if (n === undefined || n === null || isNaN(n)) return "0%";
  return (n * 100).toFixed(1) + "%";
}

/** 将 quota（毫，0.001 USD）转为 USD 显示 */
export function quotaToUSD(milli: number): number {
  return milli / 1000;
}

/** 将 USD 输入转为 quota（毫） */
export function usdToQuota(usd: number): number {
  return Math.round(usd * 1000);
}

/** 脱敏 key（如已脱敏则原样返回） */
export function maskKey(k: string): string {
  if (!k) return "";
  // 已经是脱敏格式（含 ...）则原样返回
  if (k.includes("...")) return k;
  if (k.length < 16) return "****";
  return k.slice(0, 12) + "..." + k.slice(-4);
}

/** 简单 URL 校验 */
export function isValidURL(s: string): boolean {
  if (!s) return false;
  try {
    const u = new URL(s);
    return u.protocol === "http:" || u.protocol === "https:";
  } catch {
    return false;
  }
}

/** datetime-local 值转 RFC3339（后端期望 RFC3339） */
export function localToRFC3339(localVal: string): string {
  if (!localVal) return "";
  // datetime-local 格式: YYYY-MM-DDTHH:mm，本地时区
  const d = new Date(localVal);
  if (isNaN(d.getTime())) return "";
  return d.toISOString();
}

/** ISO 时间转 datetime-local 输入值 */
export function isoToLocalInput(iso?: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  const pad = (n: number) => n.toString().padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(
    d.getHours()
  )}:${pad(d.getMinutes())}`;
}

/** 生成唯一前端 id */
export function uid(): string {
  return Math.random().toString(36).slice(2, 9);
}
