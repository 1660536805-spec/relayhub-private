// RelayHub 私用版 - cc-switch 一键部署

import { useCallback, useEffect, useState } from "react";
import {
  apiAdapters,
  apiCreateCCProfile,
  apiListCCProfiles,
  apiListTokens,
} from "../api";
import type { Adapter, CcSwitchProfile, Token } from "../types";
import { useToast } from "../components/Toast";
import {
  Badge,
  Button,
  Card,
  CopyButton,
  Countdown,
  Empty,
  Field,
  Input,
  Loading,
  Select,
} from "../components/ui";
import { fmtTime, relTime } from "../utils";

interface GeneratedLink {
  link: string;
  expires_at: string;
}

export function CCSwitchPage() {
  const toast = useToast();
  const [adapters, setAdapters] = useState<Adapter[] | null>(null);
  const [tokens, setTokens] = useState<Token[] | null>(null);
  const [profiles, setProfiles] = useState<CcSwitchProfile[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  // 表单状态
  const [tokenId, setTokenId] = useState("");
  const [targetApp, setTargetApp] = useState("");
  const [name, setName] = useState("");
  const [models, setModels] = useState(""); // 令牌允许的全部模型（逗号分隔）
  const [defaultModel, setDefaultModel] = useState(""); // CC Switch model 参数（单个）
  const [ttl, setTtl] = useState("5");
  const [apiKey, setApiKey] = useState(""); // 明文 key，用户在创建令牌时保存
  const [saving, setSaving] = useState(false);
  const [generated, setGenerated] = useState<GeneratedLink | null>(null);

  const loadMeta = useCallback(async () => {
    setError(null);
    try {
      const [a, t] = await Promise.all([apiAdapters(), apiListTokens()]);
      setAdapters(a || []);
      setTokens(t || []);
      if (a && a.length && !targetApp) setTargetApp(a[0].App);
      if (t && t.length && !tokenId) setTokenId(String(t[0].id));
    } catch (e) {
      setError(e instanceof Error ? e.message : "加载失败");
    }
  }, [targetApp, tokenId]);

  const loadProfiles = useCallback(async () => {
    try {
      const list = await apiListCCProfiles();
      setProfiles(list || []);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "加载历史失败");
    }
  }, [toast]);

  useEffect(() => {
    loadMeta();
    loadProfiles();
  }, [loadMeta, loadProfiles]);

  // 选中适配器后，自动用推荐模型填充
  const pickAdapter = (app: string) => {
    setTargetApp(app);
    const a = (adapters || []).find((x) => x.App === app);
    if (a && !models) setModels(a.Models);
  };

  // 选择令牌后，自动用该令牌允许的模型填充
  const pickToken = (tokenId: string) => {
    setTokenId(tokenId);
    const t = (tokens || []).find((x) => x.id === Number(tokenId));
    if (t && t.models_allowed) {
      setModels(t.models_allowed);
      // 默认选第一个模型
      const first = t.models_allowed.split(",")[0].trim();
      setDefaultModel(first);
    }
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!tokenId) {
      toast.warning("请选择令牌");
      return;
    }
    if (!targetApp) {
      toast.warning("请选择目标智能体");
      return;
    }
    if (!name.trim()) {
      toast.warning("请填写配置名");
      return;
    }
    if (!apiKey.trim()) {
      toast.warning("请输入令牌 API Key（创建令牌时显示的明文）");
      return;
    }
    const ttlNum = Number(ttl);
    if (isNaN(ttlNum) || ttlNum <= 0) {
      toast.warning("TTL 需为正整数");
      return;
    }
    setSaving(true);
    setGenerated(null);
    try {
      const r = await apiCreateCCProfile({
        token_id: Number(tokenId),
        name: name.trim(),
        target_app: targetApp,
        models: models.trim(),
        default_model: defaultModel.trim(),
        ttl_minutes: ttlNum,
        api_key: apiKey.trim(),
      });
      setGenerated({ link: r.link, expires_at: r.expires_at });
      toast.success("部署链接已生成");
      setApiKey(""); // 用完即清，不留明文在内存
      loadProfiles();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "生成失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>cc-switch 部署</h1>
          <div className="desc">为 Claude Code / Codex / Cursor 等智能体生成一键部署链接</div>
        </div>
      </div>

      {error ? (
        <div className="alert alert-danger">
          <span className="ico mono">!</span>
          <span>{error}</span>
        </div>
      ) : null}

      {/* 适配器列表 */}
      <Card title="适配器" sub={adapters ? `${adapters.length} 个` : ""}>
        {adapters === null ? (
          <Loading text="加载适配器..." />
        ) : adapters.length === 0 ? (
          <Empty text="暂无适配器" />
        ) : (
          <div className="adapter-grid">
            {adapters
              .slice()
              .sort((a, b) => a.App.localeCompare(b.App))
              .map((a) => (
                <div key={a.App} className="adapter-card">
                  <div className="name">
                    <span>{a.DisplayName}</span>
                    <Badge kind="accent">{a.App}</Badge>
                  </div>
                  <div className="proto">{a.Protocol}</div>
                  <div className="models">{a.Models}</div>
                  <div className="hint">{a.Hint}</div>
                </div>
              ))}
          </div>
        )}
      </Card>

      <div className="mt-lg grid-2">
        {/* 生成表单 */}
        <Card title="生成一键部署链接">
          {tokens === null ? (
            <Loading text="加载令牌..." />
          ) : tokens.length === 0 ? (
            <Empty text="请先在「令牌」页创建一个令牌" />
          ) : (
            <>
              <form onSubmit={submit}>
              <Field label="选择令牌" required hint="选择令牌后自动填充该令牌允许的模型">
                <Select value={tokenId} onChange={(e) => pickToken(e.target.value)}>
                  {tokens.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name} (#{t.id}){t.models_allowed ? ` [模型: ${t.models_allowed}]` : " [全部模型]"}
                    </option>
                  ))}
                </Select>
              </Field>

              <Field label="目标智能体" required>
                <Select
                  value={targetApp}
                  onChange={(e) => pickAdapter(e.target.value)}
                >
                  {(adapters || [])
                    .slice()
                    .sort((a, b) => a.App.localeCompare(b.App))
                    .map((a) => (
                      <option key={a.App} value={a.App}>
                        {a.DisplayName} ({a.App})
                      </option>
                    ))}
                </Select>
              </Field>

              <Field label="配置名" required hint="本地配置标识，如 my-relayhub">
                <Input
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="my-relayhub"
                />
              </Field>

              <Field label="默认模型" required hint="Codex 启动时使用的模型；可运行时用 /model 切换">
                <Select
                  value={defaultModel}
                  onChange={(e) => setDefaultModel(e.target.value)}
                >
                  <option value="">请选择...</option>
                  {models.split(",").map((m) => {
                    const id = m.trim();
                    if (!id) return null;
                    return (
                      <option key={id} value={id}>{id}</option>
                    );
                  })}
                </Select>
              </Field>

              {models && (
                <Field label="令牌可用模型" hint="该令牌允许的全部模型，Codex 中可用 /model 命令切换">
                  <div className="muted" style={{ fontSize: 12, lineHeight: 2 }}>
                    {models.split(",").map((m, i) => {
                      const id = m.trim();
                      if (!id) return null;
                      return (
                        <span key={i} className={`model-tag ${id === defaultModel ? "model-tag-active" : ""}`}>
                          {id}
                        </span>
                      );
                    })}
                  </div>
                </Field>
              )}

              <Field
                label="令牌 API Key"
                required
                hint="创建令牌时一次性显示的明文 key；出于安全考虑不在数据库存储，请粘贴此处"
              >
                <Input
                  type="password"
                  value={apiKey}
                  onChange={(e) => setApiKey(e.target.value)}
                  placeholder="sk-relayhub-..."
                  spellCheck={false}
                  autoComplete="off"
                />
              </Field>

              <Field label="TTL（分钟）" required hint="链接有效期，默认 5 分钟">
                <Input
                  type="number"
                  min={1}
                  value={ttl}
                  onChange={(e) => setTtl(e.target.value)}
                />
              </Field>

              <Button type="submit" variant="primary" loading={saving} style={{ marginTop: 4 }}>
                生成部署链接
              </Button>
            </form>

            {/* 多模型 TOML 配置导出 */}
            {models && (
              <div className="toml-export-block">
                <div className="toml-export-head row-between">
                  <div>
                    <strong>Codex / GPT 多模型下拉配置</strong>
                    <div className="muted" style={{ fontSize: 12 }}>
                      写入 ~/.codex/config.toml，每个模型都是下拉框独立选项
                    </div>
                  </div>
                </div>
                <TomlExport
                  models={models}
                  defaultModel={defaultModel}
                  apiKey={apiKey}
                  baseUrl={window.location.origin + "/v1"}
                />
              </div>
            )}
            </>
          )}
        </Card>

        {/* 生成结果 */}
        <Card title="部署链接" sub={generated ? "已生成" : "尚未生成"}>
          {!generated ? (
            <Empty text="填写左侧表单后生成链接" />
          ) : (
            <div className="link-block">
              <div className="row-between">
                <strong>ccswitch:// 链接</strong>
                <span className="muted">
                  剩余有效期 <Countdown expiresAt={generated.expires_at} />
                </span>
              </div>
              <div className="link-url">{generated.link}</div>
              <div className="row gap-sm">
                <CopyButton text={generated.link} label="复制链接" size="default" />
                <Button
                  variant="primary"
                  onClick={() => {
                    // 由浏览器调用本机协议处理器打开 ccswitch://
                    window.location.href = generated.link;
                    toast.info("已请求打开 ccswitch 协议，请留意系统弹窗");
                  }}
                >
                  一键打开
                </Button>
              </div>
              <div className="muted mt-sm" style={{ lineHeight: 1.6 }}>
                说明：链接已携带 HMAC 签名与过期时间，目标智能体导入后会自动激活并指向本 RelayHub
                实例的 /v1 端点。链接含明文令牌，请勿外泄。
              </div>
            </div>
          )}
        </Card>
      </div>

      {/* 历史 profile */}
      <div className="mt-lg">
        <Card title="历史部署记录" sub={profiles ? `${profiles.length} 条` : ""} pad={false}>
          {profiles === null ? (
            <Loading text="加载历史..." />
          ) : profiles.length === 0 ? (
            <Empty text="还没有部署记录" />
          ) : (
            <div className="tbl-wrap">
              <table className="tbl">
                <thead>
                  <tr>
                    <th>配置名</th>
                    <th>目标</th>
                    <th>令牌</th>
                    <th>模型</th>
                    <th>过期</th>
                    <th>状态</th>
                  </tr>
                </thead>
                <tbody>
                  {profiles.map((p) => {
                const expired = new Date(p.expires_at).getTime() < Date.now();
                return (
                  <tr key={p.id}>
                    <td className="td-mono">{p.name}</td>
                    <td>
                      <Badge kind="info">{p.target_app}</Badge>
                    </td>
                    <td className="td-mono">#{p.token_id}</td>
                    <td className="td-mono ellipsis" style={{ maxWidth: 200 }}>
                      {p.models || <span className="faint">—</span>}
                    </td>
                    <td className="td-mono">
                      <span title={fmtTime(p.expires_at)}>
                        {expired ? "已过期" : relTime(p.expires_at)}
                      </span>
                    </td>
                    <td>
                      {expired ? (
                        <Badge kind="neutral">过期</Badge>
                      ) : p.activated ? (
                        <Badge kind="success">已激活</Badge>
                      ) : (
                        <Badge kind="warning">待激活</Badge>
                      )}
                    </td>
                  </tr>
                );
              })}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      </div>
    </div>
  );
}

// ============= TomlExport: 生成 Codex/GPT 多模型下拉 TOML 配置 =============
function TomlExport({
  models,
  defaultModel,
  apiKey,
  baseUrl,
}: {
  models: string;
  defaultModel: string;
  apiKey: string;
  baseUrl: string;
}) {
  const toast = useToast();
  const modelList = models.split(",").map((m) => m.trim()).filter(Boolean);

  // 把模型名转成合法的 TOML key（去掉非字母数字，用短横线连接）
  const idOf = (m: string) => {
    const s = m.replace(/[^a-zA-Z0-9]+/g, "-").replace(/^-+|-+$/g, "").toLowerCase();
    return s.length ? s : "model";
  };

  const defaultId = defaultModel ? idOf(defaultModel) : (modelList[0] ? idOf(modelList[0]) : "");
  const envKeyName = "RELAYHUB_API_KEY";

  // 生成 TOML
  let toml = "# ============================================================\n";
  toml += "# RelayHub 多模型配置 - 写入 ~/.codex/config.toml\n";
  toml += "# 每个模型在 GPT/Codex 桌面端「自定义 → 模型」下拉框中都是独立选项\n";
  toml += `# API Key: 在环境变量里设置一次即可:  export ${envKeyName}="<你的API Key>"\n`;
  toml += "# ============================================================\n\n";
  toml += `# 默认激活的模型\n`;
  if (defaultId && modelList.includes(defaultModel)) {
    toml += `model_provider = "rh-${defaultId}"\n`;
    toml += `model = "${defaultModel}"\n`;
  } else if (modelList.length) {
    toml += `model_provider = "rh-${idOf(modelList[0])}"\n`;
    toml += `model = "${modelList[0]}"\n`;
  }
  toml += `model_reasoning_effort = "high"\n`;
  toml += `request_timeout = 120\n`;
  toml += `stream_max_retries = 8\n\n`;

  for (const m of modelList) {
    const id = idOf(m);
    toml += `[model_providers.rh-${id}]\n`;
    toml += `name = "${m} (RelayHub)"\n`;
    toml += `base_url = "${baseUrl}"\n`;
    toml += `env_key = "${envKeyName}"\n`;
    toml += `wire_api = "responses"\n`;
    toml += `requires_openai_auth = false\n`;
    toml += `request_max_retries = 4\n\n`;
  }

  const copyToml = () => {
    navigator.clipboard.writeText(toml).then(() => {
      toast.success("TOML 配置已复制到剪贴板");
    });
  };

  const copyExportCmd = () => {
    if (!apiKey.trim()) {
      toast.warning("请先输入令牌 API Key");
      return;
    }
    const cmd = `export ${envKeyName}="${apiKey.trim()}"`;
    navigator.clipboard.writeText(cmd).then(() => {
      toast.success("环境变量命令已复制，粘贴到终端执行");
    });
  };

  const downloadToml = () => {
    const blob = new Blob([toml], { type: "text/plain" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "codex-config.toml";
    a.click();
    URL.revokeObjectURL(a.href);
    toast.success("已下载 codex-config.toml，复制到 ~/.codex/config.toml 即可");
  };

  return (
    <div className="toml-box">
      <div className="toml-actions row gap-sm">
        <Button size="sm" variant="ghost" onClick={copyToml}>复制 TOML</Button>
        <Button size="sm" variant="ghost" onClick={copyExportCmd}>
          复制 export 命令{apiKey.trim() ? "" : "（需先填API Key）"}
        </Button>
        <Button size="sm" variant="ghost" onClick={downloadToml}>下载文件</Button>
      </div>
      <pre className="toml-content">{toml}</pre>
      <div className="toml-steps muted" style={{ fontSize: 12, lineHeight: 1.7 }}>
        <div><strong>使用步骤：</strong></div>
        <div>1. 把 API Key 写入环境变量：运行上面的 <code>export {envKeyName}=...</code> 命令</div>
        <div>2. 复制 TOML 到 <code>~/.codex/config.toml</code>（或下载文件覆盖）</div>
        <div>3. 重启 GPT / Codex，在「自定义 → 模型」下拉框即可看到全部模型</div>
      </div>
    </div>
  );
}
