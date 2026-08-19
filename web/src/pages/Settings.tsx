// RelayHub 私用版 - 设置 / 系统信息

import { useState } from "react";
import { apiHealthz } from "../api";
import { useToast } from "../components/Toast";
import { Badge, Button, Card, CopyButton } from "../components/ui";

export function SettingsPage() {
  const toast = useToast();
  // 当前访问地址即对外 PublicBaseURL（只读展示）
  const baseURL = window.location.origin;
  const [health, setHealth] = useState<"idle" | "checking" | "ok" | "fail">("idle");
  const [healthMsg, setHealthMsg] = useState<string>("");

  const checkHealth = async () => {
    setHealth("checking");
    setHealthMsg("");
    try {
      const r = await apiHealthz();
      setHealth("ok");
      setHealthMsg(r && r.status ? `status: ${r.status}` : "ok");
      toast.success("健康检查通过");
    } catch (e) {
      setHealth("fail");
      setHealthMsg(e instanceof Error ? e.message : "请求失败");
      toast.error("健康检查失败");
    }
  };

  // 下游 API 文档片段
  const chatCurl = `curl -X POST ${baseURL}/v1/chat/completions \\
  -H "Authorization: Bearer sk-relayhub-xxxx" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "gpt-5",
    "messages": [
      {"role": "user", "content": "你好"}
    ]
  }'`;

  const modelsCurl = `curl ${baseURL}/v1/models \\
  -H "Authorization: Bearer sk-relayhub-xxxx"`;

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>设置</h1>
          <div className="desc">系统信息、健康检查与下游 API 使用说明</div>
        </div>
      </div>

      <div className="grid-2">
        <Card title="基础信息">
          <div className="kv">
            <div className="k">PublicBaseURL</div>
            <div className="v mono">{baseURL}</div>

            <div className="k">下游 API 根</div>
            <div className="v mono">{baseURL}/v1</div>

            <div className="k">管理 API 根</div>
            <div className="v mono">{baseURL}/api</div>

            <div className="k">健康检查</div>
            <div className="v">
              <Badge kind="neutral">GET /healthz</Badge>
            </div>
          </div>
          <div className="muted mt-md" style={{ lineHeight: 1.6 }}>
            说明：PublicBaseURL 由后端配置决定，前端展示的是你当前访问本控制台的地址。
            cc-switch 部署链接与文档示例均基于此地址生成。
          </div>
        </Card>

        <Card title="健康检查">
          <div className="row-between">
            <div className="row gap-sm">
              <span>后端状态：</span>
              {health === "idle" ? (
                <Badge kind="neutral">未检测</Badge>
              ) : health === "checking" ? (
                <Badge kind="warning">检测中</Badge>
              ) : health === "ok" ? (
                <Badge kind="success">正常</Badge>
              ) : (
                <Badge kind="danger">异常</Badge>
              )}
            </div>
            <Button size="sm" variant="primary" loading={health === "checking"} onClick={checkHealth}>
              立即检测
            </Button>
          </div>
          {healthMsg ? (
            <div className="valuebox mt-md">{healthMsg}</div>
          ) : null}
          <div className="muted mt-md" style={{ lineHeight: 1.6 }}>
            健康检查调用公开接口 <span className="mono">GET /healthz</span>，返回
            <span className="mono"> {"{status: ok}"}</span> 即代表后端在线。
          </div>
        </Card>
      </div>

      <div className="mt-lg">
        <Card title="下游 API 使用说明" sub="OpenAI 兼容协议">
          <div className="alert alert-info">
            <span className="ico mono">i</span>
            <div style={{ lineHeight: 1.7 }}>
              下游客户端（Cursor、OpenCode、自研脚本等）只需将
              <b> Base URL</b> 指向
              <span className="mono" style={{ color: "var(--accent)" }}> {baseURL}/v1 </span>
              并携带一个 <span className="mono">sk-relayhub-*</span> 令牌即可。RelayHub
              网关会自动根据渠道类型做协议转换。
            </div>
          </div>

          <div className="field" style={{ marginTop: 18 }}>
            <span className="field-label">
              Chat Completions
              <span className="muted" style={{ marginLeft: 8 }}>POST /v1/chat/completions</span>
            </span>
            <div className="codebox">
              <CodeLine tokens={highlightCurl(chatCurl)} />
            </div>
            <div className="row gap-sm mt-sm">
              <CopyButton text={chatCurl} label="复制 curl" size="sm" />
            </div>
          </div>

          <div className="field" style={{ marginTop: 22 }}>
            <span className="field-label">
              List Models
              <span className="muted" style={{ marginLeft: 8 }}>GET /v1/models</span>
            </span>
            <div className="codebox">
              <CodeLine tokens={highlightCurl(modelsCurl)} />
            </div>
            <div className="row gap-sm mt-sm">
              <CopyButton text={modelsCurl} label="复制 curl" size="sm" />
            </div>
          </div>

          <div className="alert alert-warning mt-md">
            <span className="ico mono">!</span>
            <div style={{ lineHeight: 1.6 }}>
              <strong>安全提示：</strong>
              令牌等同于上游 API Key，请勿提交到公开仓库或日志中。
              如令牌泄露，请立即在「令牌」页删除并重建。
            </div>
          </div>
        </Card>
      </div>
    </div>
  );
}

/** 简易 curl 高亮：把关键字、字符串、注释着色 */
function highlightCurl(s: string): { text: string; cls?: string }[] {
  const tokens: { text: string; cls?: string }[] = [];
  // 按 \"...\" 字符串切分
  const parts = s.split(/(\"[^\"]*\")/g);
  for (const part of parts) {
    if (!part) continue;
    if (/^\"[^\"]*\"$/.test(part)) {
      tokens.push({ text: part, cls: "str" });
    } else if (/^(curl|POST|GET)\b/.test(part)) {
      // 把命令关键字单独着色
      const m = part.match(/^(\s*)(curl|POST|GET)/);
      if (m) {
        if (m[1]) tokens.push({ text: m[1] });
        tokens.push({ text: m[2], cls: "kw" });
        const rest = part.slice(m[1].length + m[2].length);
        if (rest) tokens.push({ text: rest });
      } else {
        tokens.push({ text: part });
      }
    } else {
      tokens.push({ text: part });
    }
  }
  return tokens;
}

function CodeLine({ tokens }: { tokens: { text: string; cls?: string }[] }) {
  return (
    <>
      {tokens.map((t, i) => (
        <span key={i} className={t.cls}>
          {t.text}
        </span>
      ))}
    </>
  );
}
