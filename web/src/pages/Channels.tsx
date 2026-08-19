// RelayHub 私用版 - 渠道管理（上游供应商）

import { useCallback, useEffect, useState } from "react";
import {
  apiCreateChannel,
  apiDeleteChannel,
  apiListChannels,
  apiResetChannel,
  apiUpdateChannel,
} from "../api";
import type { Channel } from "../types";
import { ConfirmDialog, Modal } from "../components/Modal";
import { useToast } from "../components/Toast";
import {
  Badge,
  Button,
  Card,
  Empty,
  Field,
  Input,
  Loading,
  Select,
  Textarea,
} from "../components/ui";
import { fmtTime, isValidURL } from "../utils";

const CHANNEL_TYPES = [
  { value: "openai-compatible", label: "openai-compatible" },
  { value: "anthropic", label: "anthropic" },
  { value: "gemini", label: "gemini" },
];

const STATUS = {
  0: { kind: "neutral" as const, text: "禁用" },
  1: { kind: "success" as const, text: "启用" },
  2: { kind: "danger" as const, text: "熔断" },
};

interface FormState {
  name: string;
  type: string;
  base_url: string;
  api_key: string;
  models: string;
  weight: string;
  priority: string;
  model_mapping: string;
}

const EMPTY_FORM: FormState = {
  name: "",
  type: "openai-compatible",
  base_url: "",
  api_key: "",
  models: "",
  weight: "1",
  priority: "0",
  model_mapping: "",
};

export function ChannelsPage() {
  const toast = useToast();
  const [channels, setChannels] = useState<Channel[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<Channel | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [confirmDel, setConfirmDel] = useState<Channel | null>(null);
  const [resetBusy, setResetBusy] = useState<number | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const list = await apiListChannels();
      setChannels(list || []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "加载失败");
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const openCreate = () => {
    setEditing(null);
    setShowForm(true);
  };

  const openEdit = (ch: Channel) => {
    setEditing(ch);
    setShowForm(true);
  };

  const handleReset = async (ch: Channel) => {
    setResetBusy(ch.id);
    try {
      await apiResetChannel(ch.id);
      toast.success(`已重置渠道 ${ch.name} 的熔断状态`);
      load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "重置失败");
    } finally {
      setResetBusy(null);
    }
  };

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>渠道管理</h1>
          <div className="desc">配置上游模型供应商，支持负载均衡与优先级</div>
        </div>
        <Button variant="primary" onClick={openCreate}>
          + 新建渠道
        </Button>
      </div>

      {error ? (
        <div className="alert alert-danger">
          <span className="ico mono">!</span>
          <span>{error}</span>
        </div>
      ) : null}

      <Card title="渠道列表" sub={channels ? `${channels.length} 个` : ""} pad={false}>
        {channels === null ? (
          <Loading text="加载渠道..." />
        ) : channels.length === 0 ? (
          <Empty text="还没有渠道，点击右上角新建" />
        ) : (
          <div className="tbl-wrap">
            <table className="tbl">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>类型</th>
                  <th>Base URL</th>
                  <th>模型</th>
                  <th className="td-num">权重</th>
                  <th className="td-num">优先级</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {channels.map((ch) => {
                  const st = STATUS[ch.status as 0 | 1 | 2] || STATUS[0];
                  return (
                    <tr key={ch.id}>
                      <td className="td-mono">{ch.name}</td>
                      <td>
                        <Badge kind="info">{ch.type}</Badge>
                      </td>
                      <td className="td-mono ellipsis" style={{ maxWidth: 220 }}>
                        {ch.base_url}
                      </td>
                      <td className="td-mono ellipsis" style={{ maxWidth: 220 }}>
                        {ch.models}
                      </td>
                      <td className="td-num">{ch.weight}</td>
                      <td className="td-num">{ch.priority}</td>
                      <td>
                        <Badge kind={st.kind}>{st.text}</Badge>
                        {ch.status === 2 ? (
                          <span className="muted" style={{ marginLeft: 6 }}>
                            ({ch.fail_count})
                          </span>
                        ) : null}
                      </td>
                      <td>
                        <div className="row gap-sm">
                          {ch.status === 2 ? (
                            <Button
                              size="sm"
                              variant="ghost"
                              loading={resetBusy === ch.id}
                              onClick={() => handleReset(ch)}
                            >
                              重置
                            </Button>
                          ) : null}
                          <Button size="sm" variant="ghost" onClick={() => openEdit(ch)}>
                            编辑
                          </Button>
                          <Button size="sm" variant="danger" onClick={() => setConfirmDel(ch)}>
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
        <ChannelForm
          initial={editing}
          onClose={() => setShowForm(false)}
          onSaved={() => {
            setShowForm(false);
            load();
          }}
        />
      ) : null}

      {confirmDel ? (
        <ConfirmDialog
          title="删除渠道"
          danger
          message={
            <>
              确定要删除渠道 <b style={{ color: "var(--text)" }}>{confirmDel.name}</b> 吗？
              <br />
              <span className="muted">该操作不可恢复，删除后该上游将不再被调度。</span>
            </>
          }
          confirmText="删除"
          onCancel={() => setConfirmDel(null)}
          onConfirm={async () => {
            try {
              await apiDeleteChannel(confirmDel.id);
              toast.success("已删除渠道");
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

function ChannelForm({
  initial,
  onClose,
  onSaved,
}: {
  initial: Channel | null;
  onClose: () => void;
  onSaved: () => void;
}) {
  const toast = useToast();
  const [form, setForm] = useState<FormState>(() => {
    if (!initial) return { ...EMPTY_FORM };
    return {
      name: initial.name,
      type: initial.type || "openai-compatible",
      base_url: initial.base_url,
      api_key: "", // 编辑时留空表示不修改
      models: initial.models,
      weight: String(initial.weight || 1),
      priority: String(initial.priority || 0),
      model_mapping: initial.model_mapping || "",
    };
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);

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
    if (!form.base_url.trim()) e.base_url = "请输入 Base URL";
    else if (!isValidURL(form.base_url))
      e.base_url = "URL 格式不正确（需 http/https）";
    if (!initial && !form.api_key.trim()) e.api_key = "请输入 API Key";
    if (!form.models.trim()) e.models = "请填写模型列表";
    const w = Number(form.weight);
    if (isNaN(w) || w < 0) e.weight = "权重需为非负数字";
    const p = Number(form.priority);
    if (isNaN(p)) e.priority = "优先级需为数字";
    if (form.model_mapping.trim()) {
      try {
        JSON.parse(form.model_mapping);
      } catch {
        e.model_mapping = "model_mapping 必须是合法 JSON";
      }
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
        type: form.type,
        base_url: form.base_url.trim(),
        api_key: form.api_key,
        models: form.models.trim(),
        weight: Number(form.weight) || 1,
        priority: Number(form.priority) || 0,
        model_mapping: form.model_mapping.trim(),
      };
      if (initial) {
        await apiUpdateChannel(initial.id, body);
        toast.success("渠道已更新");
      } else {
        await apiCreateChannel(body);
        toast.success("渠道已创建");
      }
      onSaved();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "保存失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={initial ? `编辑渠道：${initial.name}` : "新建渠道"}
      onClose={onClose}
      maxWidth={560}
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={saving}>
            取消
          </Button>
          <Button variant="primary" loading={saving} onClick={submit}>
            保存
          </Button>
        </>
      }
    >
      <form onSubmit={submit}>
        <Field label="名称" required error={errors.name}>
          <Input
            value={form.name}
            onChange={(e) => set("name", e.target.value)}
            placeholder="openai 主渠道"
            invalid={!!errors.name}
          />
        </Field>

        <Field label="类型" required error={errors.type}>
          <Select
            value={form.type}
            onChange={(e) => set("type", e.target.value)}
            invalid={!!errors.type}
          >
            {CHANNEL_TYPES.map((t) => (
              <option key={t.value} value={t.value}>
                {t.label}
              </option>
            ))}
          </Select>
        </Field>

        <Field label="Base URL" required error={errors.base_url} hint="上游完整地址，如 https://api.openai.com">
          <Input
            value={form.base_url}
            onChange={(e) => set("base_url", e.target.value)}
            placeholder="https://api.openai.com"
            invalid={!!errors.base_url}
            spellCheck={false}
          />
        </Field>

        <Field
          label="API Key"
          required={!initial}
          error={errors.api_key}
          hint={initial ? "留空表示不修改原 Key" : "明文输入，后端会用 AES-256-GCM 加密存储"}
        >
          <Input
            type="password"
            value={form.api_key}
            onChange={(e) => set("api_key", e.target.value)}
            placeholder={initial ? "••••••••（不修改留空）" : "sk-..."}
            invalid={!!errors.api_key}
            autoComplete="new-password"
          />
        </Field>

        <Field label="模型" required error={errors.models} hint="逗号分隔，如 gpt-5,claude-sonnet-5">
          <Input
            value={form.models}
            onChange={(e) => set("models", e.target.value)}
            placeholder="gpt-5,claude-sonnet-5"
            invalid={!!errors.models}
          />
        </Field>

        <div className="grid-2">
          <Field label="权重" error={errors.weight} hint="负载均衡权重，默认 1">
            <Input
              type="number"
              min={0}
              value={form.weight}
              onChange={(e) => set("weight", e.target.value)}
              invalid={!!errors.weight}
            />
          </Field>
          <Field label="优先级" error={errors.priority} hint="数字越大越优先">
            <Input
              type="number"
              value={form.priority}
              onChange={(e) => set("priority", e.target.value)}
              invalid={!!errors.priority}
            />
          </Field>
        </div>

        <Field
          label="Model Mapping"
          error={errors.model_mapping}
          hint='JSON 格式，对外名 → 上游名，如 {"gpt-5":"gpt-5-2025"}'
        >
          <Textarea
            rows={3}
            value={form.model_mapping}
            onChange={(e) => set("model_mapping", e.target.value)}
            placeholder='{"gpt-5":"gpt-5-2025"}'
            invalid={!!errors.model_mapping}
            spellCheck={false}
          />
        </Field>

        {initial ? (
          <div className="muted" style={{ marginTop: 4 }}>
            创建于 {fmtTime(initial.created_at)}
          </div>
        ) : null}
      </form>
    </Modal>
  );
}
