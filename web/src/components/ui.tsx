// RelayHub 私用版 - UI 原子组件

import { useEffect, useState } from "react";
import { useToast } from "./Toast";
import { copyToClipboard } from "../utils";

type BtnVariant = "default" | "primary" | "ghost" | "danger";
type BtnSize = "default" | "sm";

export function Button({
  variant = "default",
  size = "default",
  loading = false,
  icon,
  children,
  className = "",
  ...rest
}: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: BtnVariant;
  size?: BtnSize;
  loading?: boolean;
  icon?: string;
}) {
  const v =
    variant === "primary"
      ? "btn-primary"
      : variant === "ghost"
        ? "btn-ghost"
        : variant === "danger"
          ? "btn-danger"
          : "";
  const s = size === "sm" ? "btn-sm" : "";
  return (
    <button
      className={`btn ${v} ${s} ${className}`.trim()}
      disabled={loading || rest.disabled}
      {...rest}
    >
      {loading ? (
        <span className="spinner" />
      ) : icon ? (
        <span className="mono" style={{ fontSize: 13 }}>
          {icon}
        </span>
      ) : null}
      {children}
    </button>
  );
}

export function Input({
  invalid,
  className = "",
  ...rest
}: React.InputHTMLAttributes<HTMLInputElement> & { invalid?: boolean }) {
  return (
    <input
      className={`input ${invalid ? "invalid" : ""} ${className}`.trim()}
      {...rest}
    />
  );
}

export function Textarea({
  invalid,
  className = "",
  ...rest
}: React.TextareaHTMLAttributes<HTMLTextAreaElement> & { invalid?: boolean }) {
  return (
    <textarea
      className={`textarea ${invalid ? "invalid" : ""} ${className}`.trim()}
      {...rest}
    />
  );
}

export function Select({
  invalid,
  className = "",
  children,
  ...rest
}: React.SelectHTMLAttributes<HTMLSelectElement> & { invalid?: boolean }) {
  return (
    <select
      className={`select ${invalid ? "invalid" : ""} ${className}`.trim()}
      {...rest}
    >
      {children}
    </select>
  );
}

export function Field({
  label,
  hint,
  error,
  required,
  children,
}: {
  label: string;
  hint?: string;
  error?: string;
  required?: boolean;
  children: React.ReactNode;
}) {
  return (
    <label className="field">
      <span className="field-label">
        {label}
        {required ? <span style={{ color: "var(--danger)" }}>*</span> : null}
      </span>
      {children}
      {hint && !error ? <span className="field-hint">{hint}</span> : null}
      {error ? <span className="field-error">{error}</span> : null}
    </label>
  );
}

type BadgeKind =
  | "success"
  | "danger"
  | "warning"
  | "info"
  | "neutral"
  | "accent";

export function Badge({
  kind = "neutral",
  title,
  children,
}: {
  kind?: BadgeKind;
  title?: string;
  children: React.ReactNode;
}) {
  return (
    <span className={`badge badge-${kind}`} title={title}>
      {children}
    </span>
  );
}

export function Card({
  title,
  sub,
  actions,
  children,
  pad = true,
}: {
  title?: React.ReactNode;
  sub?: string;
  actions?: React.ReactNode;
  children: React.ReactNode;
  pad?: boolean;
}) {
  return (
    <section className="card">
      {title ? (
        <div className="card-head">
          <h2 className="dot">{title}</h2>
          {sub ? <span className="sub">{sub}</span> : null}
          {actions ? <div className="row gap-sm">{actions}</div> : null}
        </div>
      ) : null}
      <div className={pad ? "card-pad" : ""}>{children}</div>
    </section>
  );
}

export function Spinner({ large }: { large?: boolean }) {
  return (
    <span className={`spinner ${large ? "spinner-lg" : ""}`.trim()} />
  );
}

export function Empty({ text = "暂无数据" }: { text?: string }) {
  return (
    <div className="empty">
      <div className="ico mono">{"[ ]"}</div>
      <div>{text}</div>
    </div>
  );
}

export function Loading({ text = "加载中..." }: { text?: string }) {
  return (
    <div className="loading">
      <Spinner large />
      <div>{text}</div>
    </div>
  );
}

/** 复制按钮：点击后短暂提示已复制 */
export function CopyButton({
  text,
  label = "复制",
  size = "sm",
}: {
  text: string;
  label?: string;
  size?: BtnSize;
}) {
  const toast = useToast();
  const [copied, setCopied] = useState(false);
  return (
    <Button
      size={size}
      variant="ghost"
      onClick={async () => {
        const ok = await copyToClipboard(text);
        if (ok) {
          setCopied(true);
          toast.success("已复制到剪贴板");
          window.setTimeout(() => setCopied(false), 1500);
        } else {
          toast.error("复制失败，请手动选择复制");
        }
      }}
    >
      {copied ? "已复制" : label}
    </Button>
  );
}

/** 倒计时秒数（用于 ccswitch 链接有效期展示） */
export function Countdown({ expiresAt }: { expiresAt: string }) {
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(t);
  }, []);
  const exp = new Date(expiresAt).getTime();
  const remain = Math.max(0, exp - now);
  const sec = Math.floor(remain / 1000);
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  const pad = (n: number) => n.toString().padStart(2, "0");
  const expired = remain <= 0;
  return (
    <span className="mono" style={{ color: expired ? "var(--danger)" : "var(--warning)" }}>
      {expired ? "已过期" : `${pad(m)}:${pad(s)}`}
    </span>
  );
}
