// RelayHub 聊天 Playground - 类似 ChatGPT 的对话界面

import { useEffect, useRef, useState } from "react";
import { apiAllModels, apiListTokens } from "../api";
import type { AllModel, Token } from "../types";
import { useToast } from "../components/Toast";
import { Button, Field, Loading, Select } from "../components/ui";

interface ChatMessage {
  role: "user" | "assistant" | "system";
  content: string;
}

export function ChatPage() {
  const toast = useToast();
  const [tokens, setTokens] = useState<Token[] | null>(null);
  const [allModels, setAllModels] = useState<AllModel[]>([]);
  const [selectedToken, setSelectedToken] = useState("");
  const [tokenKey, setTokenKey] = useState("");
  const [models, setModels] = useState<string[]>([]);
  const [selectedModel, setSelectedModel] = useState("");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState("");
  const [streaming, setStreaming] = useState(false);
  const [loadingModels, setLoadingModels] = useState(false);
  const abortRef = useRef<AbortController | null>(null);
  const messagesEndRef = useRef<HTMLDivElement>(null);

  // 加载令牌列表
  useEffect(() => {
    apiListTokens()
      .then((t) => {
        setTokens(t || []);
        if (t && t.length) setSelectedToken(String(t[0].id));
      })
      .catch(() => {});
  }, []);

  // 加载所有模型
  useEffect(() => {
    apiAllModels()
      .then((m) => setAllModels(m || []))
      .catch(() => {});
  }, []);

  // 选择令牌后获取可用模型
  const pickToken = async (tokenId: string) => {
    setSelectedToken(tokenId);
    setTokenKey("");
    setModels([]);
    setSelectedModel("");
  };

  // 输入令牌 Key 后加载模型列表
  const loadModels = async () => {
    if (!tokenKey.trim()) {
      toast.warning("请输入令牌 API Key");
      return;
    }
    setLoadingModels(true);
    try {
      const res = await fetch("/v1/models", {
        headers: { Authorization: `Bearer ${tokenKey.trim()}` },
      });
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        throw new Error(err.error || `HTTP ${res.status}`);
      }
      const data = await res.json();
      const modelIds = (data.data || data.models || []).map((m: any) => m.id);
      setModels(modelIds);
      if (modelIds.length) setSelectedModel(modelIds[0]);
      toast.success(`已加载 ${modelIds.length} 个模型`);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "加载模型失败");
      setModels([]);
    } finally {
      setLoadingModels(false);
    }
  };

  // 发送消息
  const send = async () => {
    if (!tokenKey.trim()) {
      toast.warning("请先输入令牌 API Key");
      return;
    }
    if (!selectedModel) {
      toast.warning("请先选择模型");
      return;
    }
    if (!input.trim()) return;

    const userMsg: ChatMessage = { role: "user", content: input.trim() };
    const newMessages = [...messages, userMsg];
    setMessages(newMessages);
    setInput("");
    setStreaming(true);

    const controller = new AbortController();
    abortRef.current = controller;

    try {
      const res = await fetch("/v1/chat/completions", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${tokenKey.trim()}`,
        },
        body: JSON.stringify({
          model: selectedModel,
          messages: newMessages,
          stream: true,
        }),
        signal: controller.signal,
      });

      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        throw new Error(err.error?.message || err.error || `HTTP ${res.status}`);
      }

      // 流式读取
      const reader = res.body?.getReader();
      const decoder = new TextDecoder();
      let assistantContent = "";
      setMessages((prev) => [...prev, { role: "assistant", content: "" }]);

      if (reader) {
        let buffer = "";
        while (true) {
          const { done, value } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });
          const lines = buffer.split("\n");
          buffer = lines.pop() || "";

          for (const line of lines) {
            const trimmed = line.trim();
            if (!trimmed || !trimmed.startsWith("data:")) continue;
            const data = trimmed.slice(5).trim();
            if (data === "[DONE]") continue;
            try {
              const json = JSON.parse(data);
              const delta = json.choices?.[0]?.delta?.content || "";
              if (delta) {
                assistantContent += delta;
                setMessages((prev) => {
                  const next = [...prev];
                  next[next.length - 1] = {
                    role: "assistant",
                    content: assistantContent,
                  };
                  return next;
                });
              }
            } catch {
              // skip non-JSON lines
            }
          }
        }
      }
    } catch (e) {
      if ((e as Error).name === "AbortError") {
        // 用户取消
      } else {
        toast.error(e instanceof Error ? e.message : "请求失败");
      }
    } finally {
      setStreaming(false);
      abortRef.current = null;
    }
  };

  // 停止生成
  const stop = () => {
    abortRef.current?.abort();
  };

  // 清空对话
  const clearChat = () => {
    setMessages([]);
  };

  // 自动滚动到底部
  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages]);

  return (
    <div style={{ display: "flex", flexDirection: "column", height: "calc(100vh - 60px)" }}>
      <div className="page-head">
        <div>
          <h1>聊天 Playground</h1>
          <div className="desc">选择模型，直接对话（类似 ChatGPT）</div>
        </div>
      </div>

      {/* 配置栏 */}
      <div className="chat-config-bar">
        <Field label="令牌" hint="">
          <Select value={selectedToken} onChange={(e) => pickToken(e.target.value)}>
            {tokens?.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name} (#{t.id})
              </option>
            )) || <option>加载中...</option>}
          </Select>
        </Field>

        <Field label="令牌 API Key" hint="创建令牌时显示的 sk-relayhub-... ">
          <div className="row gap-sm" style={{ flex: 1 }}>
            <input
              className="input"
              type="password"
              value={tokenKey}
              onChange={(e) => setTokenKey(e.target.value)}
              placeholder="sk-relayhub-..."
              spellCheck={false}
              autoComplete="off"
              style={{ flex: 1 }}
            />
            <Button variant="ghost" onClick={loadModels} loading={loadingModels}>
              加载模型
            </Button>
          </div>
        </Field>

        <Field label="模型" hint="">
          <Select
            value={selectedModel}
            onChange={(e) => setSelectedModel(e.target.value)}
            disabled={models.length === 0}
          >
            {models.length === 0 ? (
              <option value="">请先加载模型...</option>
            ) : (
              models.map((m) => (
                <option key={m} value={m}>{m}</option>
              ))
            )}
          </Select>
        </Field>
      </div>

      {/* 聊天区域 */}
      <div className="chat-messages">
        {messages.length === 0 ? (
          <div className="chat-empty">
            <div className="chat-empty-icon">💬</div>
            <div className="chat-empty-text">
              {models.length === 0
                ? "输入令牌 API Key 并加载模型后即可开始对话"
                : `已就绪，使用 ${selectedModel} 模型，输入消息开始对话`}
            </div>
            {allModels.length > 0 && (
              <div className="chat-models-hint">
                可用模型: {allModels.map((m) => m.id).join(", ")}
              </div>
            )}
          </div>
        ) : (
          messages.map((msg, i) => (
            <div key={i} className={`chat-msg chat-msg-${msg.role}`}>
              <div className="chat-msg-role">
                {msg.role === "user" ? "🧑 你" : "🤖 AI"}
              </div>
              <div className="chat-msg-content">
                {msg.content || (streaming && i === messages.length - 1 ? "思考中..." : "")}
              </div>
            </div>
          ))
        )}
        <div ref={messagesEndRef} />
      </div>

      {/* 输入栏 */}
      <div className="chat-input-bar">
        {messages.length > 0 && (
          <Button size="sm" variant="ghost" onClick={clearChat} disabled={streaming}>
            清空对话
          </Button>
        )}
        <textarea
          className="chat-input"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              if (!streaming) send();
            }
          }}
          placeholder="输入消息... (Enter 发送, Shift+Enter 换行)"
          rows={1}
          disabled={models.length === 0}
          style={{ flex: 1 }}
        />
        {streaming ? (
          <Button variant="danger" onClick={stop}>
            停止
          </Button>
        ) : (
          <Button
            variant="primary"
            onClick={send}
            disabled={!input.trim() || models.length === 0}
          >
            发送
          </Button>
        )}
      </div>
    </div>
  );
}
