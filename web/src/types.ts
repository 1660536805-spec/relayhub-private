// RelayHub 私用版 - 前端类型定义
// 与后端 internal/models 的 JSON tag 对齐

// 渠道上游
export interface Channel {
  id: number;
  name: string;
  type: string; // openai-compatible | anthropic | gemini
  base_url: string;
  models: string; // 逗号分隔
  weight: number;
  status: number; // 0=禁用 1=启用 2=熔断
  fail_count: number;
  priority: number;
  model_mapping?: string; // JSON 字符串
  created_at: string;
  updated_at: string;
}

// 下游令牌
// 安全设计：KeyHash 存 SHA-256 用于校验；KeyEnc 存 AES-256-GCM 加密明文
// 管理后台列表返回解密后的 key（仅管理员可见）
export interface Token {
  id: number;
  name: string;
  key?: string; // 完整 API Key（列表接口返回解密后的明文）
  quota: number; // 单位 0.001 USD
  used_quota: number;
  models_allowed: string; // 逗号分隔，空表示全部
  ip_whitelist?: string;
  expires_at?: string | null;
  status: number; // 0=禁用 1=启用
  created_at: string;
  updated_at: string;
}

// 调用日志
export interface LogEntry {
  id: number;
  token_id: number;
  token_name: string;
  channel_id: number;
  channel_name: string;
  model: string;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  cost: number; // USD
  latency_ms: number;
  status: number; // 0=失败 1=成功
  error_code?: string;
  error_message?: string;
  created_at: string;
}

// 看板统计
export interface Stats {
  total_requests: number;
  success_count: number;
  failed_count: number;
  total_tokens: number;
  total_cost: number;
  success_rate: number;
}

// cc-switch 适配器
export interface Adapter {
  App: string;
  DisplayName: string;
  Protocol: string;
  Models: string;
  Hint: string;
}

// cc-switch profile
export interface CcSwitchProfile {
  id: number;
  token_id: number;
  name: string;
  target_app: string;
  models: string;
  signature: string;
  expires_at: string;
  activated: boolean;
  created_at: string;
}

// 创建 token 返回
export interface CreateTokenResp {
  id: number;
  key: string;
  message?: string;
}

// 创建 channel / profile 返回
export interface CreateIdResp {
  id: number;
}

// cc-switch link 返回
export interface CcSwitchLinkResp {
  link: string;
  expires_at: string;
}

// setup 返回
export interface SetupResp {
  message?: string;
  username?: string;
  password?: string;
  error?: string;
}

// 通用 API 错误
export interface ApiError extends Error {
  status: number;
  code?: string;
}

// 所有可用模型（聚合所有渠道）
// is_alias=true 表示是映射别名（如 gpt-5-codex → deepseek-chat）
export interface AllModel {
  id: string;
  channel: string;
  is_alias?: boolean;
  alias_of?: string;
}
