// RelayHub 私用版 - 令牌管理（下游分发的 sk-relayhub-* 子密钥）

import { useCallback, useEffect, useMemo, useState } from "react";
import { apiAllModels, apiCreateToken, apiDeleteToken, apiListTokens, apiUpdateToken } from "../api";
import type { AllModel, CreateTokenResp, Token } from "../types";
import { ConfirmDialog, Modal } from "../components/Modal";
import { useToast } from "../components/Toast";
import {
  Badge,
  Button,
  Card,
  CopyButton,
  Empty,
  Field,
  Input,
  Loading,
  Textarea,
} from "../components/ui";
import {
  fmtTime,
  isoToLocalInput,
  localToRFC3339,
  quotaToUSD,
  relTime,
  usdToQuota,
} from "../utils";

interface FormState {
  name: string;
  quota: string; // 以 USD 输入
  models_allowed: string;
  ip_whitelist: string;
  expires_at: string; // datetime-local 字符串
}

const EMPTY: FormState = {
  name: "",
  quota: "1",
  models_allowed: "",
  ip_whitelist: "",
  expires_at: "",
};

export function TokensPage() {
  const toast = useToast();
  const [tokens, setTokens] = useState<Token[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [editing, setEditing] = useState<Token | null>(null);
  const [confirmDel, setConfirmDel] = useState<Token | null>(null);
  const [createdKey, setCreatedKey] = useState<CreateTokenResp | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const list = await apiListTokens();
      setTokens(list || []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "加载失败");
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>令牌管理</h1>
          <div className="desc">对下游分发 sk-relayhub-* 令牌，带额度 / 模型 / IP / 过期控制</div>
        </div>
        <Button variant="primary" onClick={() => { setEditing(null); setShowForm(true); }}>
          + 新建令牌
        </Button>
      </div>

      {error ? (
        <div className="alert alert-danger">
          <span className="ico mono">!</span>
          <span>{error}</span>
        </div>
      ) : null}

      <Card title="令牌列表" sub={tokens ? `${tokens.length} 个` : ""} pad={false}>
        {tokens === null ? (
          <Loading text="加载令牌..." />
        ) : tokens.length === 0 ? (
          <Empty text="还没有令牌，点击右上角新建" />
        ) : (
          <div className="tbl-wrap">
            <table className="tbl">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>API Key</th>
                  <th className="td-num">额度剩余</th>
                  <th>允许模型</th>
                  <th>过期</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {tokens.map((t) => {
                  const remaining = t.quota > 0 ? Math.max(0, t.quota - t.used_quota) : null;
                  return (
                    <tr key={t.id}>
                      <td className="td-mono">{t.name}</td>
                      <td className="td-mono">
                        {t.key ? (
                          <div className="token-key-cell">
                            <span className="token-key-masked" title={t.key}>
                              {t.key.slice(0, 8)}••••••{t.key.slice(-8)}
                            </span>
                            <CopyButton text={t.key} label="复制" size="sm" />
                          </div>
                        ) : (
                          <span className="faint" title="旧版令牌未加密存储明文，请新建令牌使用">
                            旧版（请重新创建）
                          </span>
                        )}
                      </td>
                      <td className="td-num">
                        {remaining === null ? (
                          <span className="faint">∞</span>
                        ) : (
                          <span>
                            {quotaToUSD(remaining).toFixed(3)}
                            <span className="faint"> USD</span>
                          </span>
                        )}
                      </td>
                      <td className="td-mono ellipsis" style={{ maxWidth: 180 }}>
                        {t.models_allowed || <span className="faint">全部</span>}
                      </td>
                      <td className="td-mono">
                        {t.expires_at ? (
                          <span title={fmtTime(t.expires_at)}>{relTime(t.expires_at)}</span>
                        ) : (
                          <span className="faint">永不过期</span>
                        )}
                      </td>
                      <td>
                        {t.status === 1 ? <Badge kind="success">启用</Badge> : <Badge kind="neutral">禁用</Badge>}
                      </td>
                      <td>
                        <div className="row gap-sm">
                          <Button size="sm" variant="ghost" onClick={() => { setEditing(t); setShowForm(true); }}>
                            编辑
                          </Button>
                          <Button size="sm" variant="danger" onClick={() => setConfirmDel(t)}>
                            删除
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {showForm ? (
        <TokenForm
          initial={editing}
          onClose={() => setShowForm(false)}
          onCreated={(r) => {
            setShowForm(false);
            setCreatedKey(r);
            load();
          }}
          onUpdated={() => {
            setShowForm(false);
            load();
          }}
        />
      ) : null}

      {createdKey ? (
        <CreatedKeyModal data={createdKey} onClose={() => setCreatedKey(null)} />
      ) : null}

      {confirmDel ? (
        <ConfirmDialog
          title="删除令牌"
          danger
          message={
            <>
              确定要删除令牌 <b style={{ color: "var(--text)" }}>{confirmDel.name}</b> 吗？
              <br />
              <span className="muted">删除后该令牌立即失效，下游调用将返回 401。</span>
            </>
          }
          confirmText="删除"
          onCancel={() => setConfirmDel(null)}
          onConfirm={async () => {
            try {
              await apiDeleteToken(confirmDel.id);
              toast.success("已删除令牌");
              setConfirmDel(null);
              load();
            } catch (e) {
              toast.error(e instanceof Error ? e.message : "删除失败");
            }
          }}
        />
      ) : null}
    </div>
  );
}

function TokenForm({
  initial,
  onClose,
  onCreated,
  onUpdated,
}: {
  initial: Token | null;
  onClose: () => void;
  onCreated: (r: CreateTokenResp) => void;
  onUpdated: () => void;
}) {
  const toast = useToast();
  const [allModels, setAllModels] = useState<AllModel[]>([]);
  const [form, setForm] = useState<FormState>(() => {
    if (!initial) return { ...EMPTY };
    return {
      name: initial.name,
      quota: initial.quota > 0 ? String(quotaToUSD(initial.quota)) : "0",
      models_allowed: initial.models_allowed,
      ip_whitelist: initial.ip_whitelist || "",
      expires_at: isoToLocalInput(initial.expires_at),
    };
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);

  // 加载所有可用模型
  useEffect(() => {
    apiAllModels().then(setAllModels).catch(() => {});
  }, []);

  // 解析已选模型
  const selectedModels = useMemo(() => {
    return new Set(form.models_allowed.split(",").map((s) => s.trim()).filter(Boolean));
  }, [form.models_allowed]);

  const toggleModel = (modelId: string) => {
    const next = new Set(selectedModels);
    if (next.has(modelId)) {
      next.delete(modelId);
    } else {
      next.add(modelId);
    }
    setForm((f) => ({ ...f, models_allowed: Array.from(next).join(",") }));
  };

  const selectAllModels = () => {
    setForm((f) => ({ ...f, models_allowed: allModels.map((m) => m.id).join(",") }));
  };

  const clearAllModels = () => {
    setForm((f) => ({ ...f, models_allowed: "" }));
  };

  const set = (k: keyof FormState, v: string) => {
    setForm((f) => ({ ...f, [k]: v }));
    setErrors((e) => {
      if (!e[k]) return e;
      const next = { ...e };
      delete next[k];
      return next;
    });
  };

  const validate = (): boolean => {
    const e: Record<string, string> = {};
    if (!form.name.trim()) e.name = "请输入名称";
    const q = Number(form.quota);
    if (isNaN(q) || q < 0) e.quota = "额度需为非负数字";
    // IP 白名单非必填，填了做简单格式提示（逗号分隔，每项为 IP 或 CIDR）
    if (form.ip_whitelist.trim()) {
      const items = form.ip_whitelist.split(",").map((s) => s.trim()).filter(Boolean);
      const bad = items.filter((s) => !/^[0-9.:/]+$/.test(s));
      if (bad.length) e.ip_whitelist = "IP 格式不正确，应为 1.2.3.4 或 1.2.3.0/24";
    }
    if (form.expires_at) {
      const iso = localToRFC3339(form.expires_at);
      if (!iso) e.expires_at = "过期时间格式不正确";
    }
    setErrors(e);
    return Object.keys(e).length === 0;
  };

  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!validate()) {
      toast.warning("请修正表单错误");
      return;
    }
    setSaving(true);
    try {
      const body = {
        name: form.name.trim(),
        quota: usdToQuota(Number(form.quota) || 0),
        models_allowed: form.models_allowed.trim(),
        ip_whitelist: form.ip_whitelist.trim(),
        expires_at: form.expires_at ? localToRFC3339(form.expires_at) : null,
      };
      if (initial) {
        await apiUpdateToken(initial.id, body);
        toast.success("令牌已更新");
        onUpdated();
      } else {
        const r = await apiCreateToken(body);
        toast.success("令牌已创建");
        onCreated(r);
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "保存失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={initial ? `编辑令牌：${initial.name}` : "新建令牌"}
      onClose={onClose}
      maxWidth={560}
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={saving}>
            取消
          </Button>
          <Button variant="primary" loading={saving} onClick={submit}>
            {initial ? "保存" : "创建并生成 Key"}
          </Button>
        </>
      }
    >
      <form onSubmit={submit}>
        <Field label="名称" required error={errors.name}>
          <Input
            value={form.name}
            onChange={(e) => set("name", e.target.value)}
            placeholder="production-app"
            invalid={!!errors.name}
          />
        </Field>

        <Field label="额度" error={errors.quota} hint="单位 USD；1 = 1 美元，0 表示不限额度">
          <div className="input-affix">
            <span className="prefix">$</span>
            <input
              className="input"
              type="number"
              min={0}
              step="0.001"
              value={form.quota}
              onChange={(e) => set("quota", e.target.value)}
            />
          </div>
        </Field>

        <Field
          label="允许模型"
          hint="勾选该令牌可访问的模型；留空表示允许全部"
        >
          {allModels.length === 0 ? (
            <div className="muted" style={{ fontSize: 13 }}>
              暂无可用模型，请先在渠道管理中添加渠道和模型
            </div>
          ) : (
            <div>
              <div className="row gap-sm" style={{ marginBottom: 8 }}>
                <Button size="sm" variant="ghost" onClick={selectAllModels}>全选</Button>
                <Button size="sm" variant="ghost" onClick={clearAllModels}>清空</Button>
                <span className="muted" style={{ fontSize: 12, lineHeight: "28px" }}>
                  已选 {selectedModels.size} / {allModels.length} 个模型
                </span>
              </div>
              <div className="model-checkbox-grid">
                {allModels.map((m) => (
                  <label key={m.id} className={`model-checkbox-item${m.is_alias ? " is-alias" : ""}`}>
                    <input
                      type="checkbox"
                      checked={selectedModels.has(m.id)}
                      onChange={() => toggleModel(m.id)}
                    />
                    <span className="model-id">
                      {m.id}
                      {m.is_alias ? (
                        <span className="model-alias-badge">→{m.alias_of}</span>
                      ) : null}
                    </span>
                    <span className="model-channel">{m.channel}</span>
                  </label>
                ))}
              </div>
            </div>
          )}
        </Field>

        <Field
          label="IP 白名单"
          error={errors.ip_whitelist}
          hint="逗号分隔，支持 1.2.3.4 或 CIDR 1.2.3.0/24；留空不限制"
        >
          <Input
            value={form.ip_whitelist}
            onChange={(e) => set("ip_whitelist", e.target.value)}
            placeholder="203.0.113.0/24,198.51.100.5"
            invalid={!!errors.ip_whitelist}
          />
        </Field>

        <Field label="过期时间" error={errors.expires_at} hint="本地时区；留空表示永不过期">
          <Input
            type="datetime-local"
            value={form.expires_at}
            onChange={(e) => set("expires_at", e.target.value)}
            invalid={!!errors.expires_at}
          />
        </Field>

        {initial ? (
          <div className="muted" style={{ marginTop: 4 }}>
            创建于 {fmtTime(initial.created_at)} · API Key 可在令牌列表中查看复制
          </div>
        ) : null}
      </form>
    </Modal>
  );
}

function CreatedKeyModal({
  data,
  onClose,
}: {
  data: CreateTokenResp;
  onClose: () => void;
}) {
  return (
    <Modal
      title="令牌创建成功"
      onClose={onClose}
      footer={
        <Button variant="primary" onClick={onClose}>
          我已保存
        </Button>
      }
    >
      <div className="alert alert-info">
        <span className="ico mono">i</span>
        <div>
          <strong>令牌创建成功</strong>
          <div style={{ fontSize: 12, marginTop: 4, lineHeight: 1.6 }}>
            完整 Key 已加密存储，可在「令牌管理」列表中随时查看和复制。
          </div>
        </div>
      </div>

      <div className="field" style={{ marginTop: 16 }}>
        <span className="field-label">完整 Key</span>
        <div className="valuebox">{data.key}</div>
        <div className="row gap-sm" style={{ marginTop: 8 }}>
          <CopyButton text={data.key} label="复制 Key" size="default" />
          <span className="muted">ID: #{data.id}</span>
        </div>
      </div>
    </Modal>
  );
}
