// RelayHub 私用版 - 看板

import { useEffect, useState } from "react";
import { apiListLogs, apiStats } from "../api";
import type { LogEntry, Stats } from "../types";
import { Badge, Button, Card, Empty, Loading } from "../components/ui";
import {
  fmtNum,
  fmtPct,
  fmtTime,
  fmtUSD,
} from "../utils";

export function DashboardPage() {
  const [stats, setStats] = useState<Stats | null>(null);
  const [logs, setLogs] = useState<LogEntry[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = async () => {
    setError(null);
    try {
      const [s, l] = await Promise.all([apiStats(), apiListLogs(50, 0)]);
      setStats(s);
      setLogs(l);
    } catch (e) {
      setError(e instanceof Error ? e.message : "加载失败");
    }
  };

  useEffect(() => {
    load();
  }, []);

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>运营看板</h1>
          <div className="desc">最近 24 小时调用统计与最近 50 条日志</div>
        </div>
        <Button variant="ghost" size="sm" onClick={load}>
          刷新
        </Button>
      </div>

      {error ? (
        <div className="alert alert-danger">
          <span className="ico mono">!</span>
          <span>{error}</span>
        </div>
      ) : null}

      <div className="stat-grid">
        <StatCard
          label="总请求数"
          value={stats ? fmtNum(stats.total_requests) : "—"}
          sub={stats ? `成功 ${fmtNum(stats.success_count)} / 失败 ${fmtNum(stats.failed_count)}` : ""}
        />
        <StatCard
          label="成功率"
          value={stats ? fmtPct(stats.success_rate) : "—"}
          accent={stats ? (stats.success_rate >= 0.9 ? "success" : "warning") : undefined}
          sub="基于 24h 日志"
        />
        <StatCard
          label="总 Token"
          value={stats ? fmtNum(stats.total_tokens) : "—"}
          sub="prompt + completion"
        />
        <StatCard
          label="总成本"
          value={stats ? fmtUSD(stats.total_cost) : "—"}
          accent="accent"
          sub="USD · 24h"
        />
      </div>

      <div className="mt-lg">
        <Card
          title="最近调用日志"
          sub="最新 50 条"
          pad={false}
          actions={
            <span className="muted">实时刷新需手动点击</span>
          }
        >
          {logs === null ? (
            <Loading text="加载日志中..." />
          ) : logs.length === 0 ? (
            <Empty text="还没有调用日志" />
          ) : (
            <LogsTable logs={logs} compact />
          )}
        </Card>
      </div>
    </div>
  );
}

function StatCard({
  label,
  value,
  sub,
  accent,
}: {
  label: string;
  value: string;
  sub?: string;
  accent?: "success" | "warning" | "accent";
}) {
  return (
    <div className="stat-card">
      <div className="label">{label}</div>
      <div className={`value ${accent || ""}`}>{value}</div>
      {sub ? <div className="sub">{sub}</div> : null}
    </div>
  );
}

/** 日志表格（看板与日志页复用） */
export function LogsTable({
  logs,
  compact,
}: {
  logs: LogEntry[];
  compact?: boolean;
}) {
  return (
    <div className="tbl-wrap">
      <table className="tbl">
        <thead>
          <tr>
            <th>时间</th>
            <th>令牌</th>
            <th>渠道</th>
            <th>模型</th>
            <th className="td-num">Token</th>
            {!compact ? <th className="td-num">成本</th> : null}
            {!compact ? <th className="td-num">延迟</th> : null}
            <th>状态</th>
          </tr>
        </thead>
        <tbody>
          {logs.map((l) => (
            <tr key={l.id}>
              <td className="td-mono nowrap">{fmtTime(l.created_at)}</td>
              <td className="td-mono ellipsis" style={{ maxWidth: 140 }}>
                {l.token_name || `#${l.token_id}`}
              </td>
              <td className="td-mono ellipsis" style={{ maxWidth: 140 }}>
                {l.channel_name || `#${l.channel_id}`}
              </td>
              <td className="td-mono ellipsis" style={{ maxWidth: 200 }}>
                {l.model}
              </td>
              <td className="td-num">{fmtNum(l.total_tokens)}</td>
              {!compact ? <td className="td-num">{fmtUSD(l.cost)}</td> : null}
              {!compact ? <td className="td-num">{l.latency_ms} ms</td> : null}
              <td>
                {l.status === 1 ? (
                  <Badge kind="success">成功</Badge>
                ) : (
                  <Badge kind="danger" title={l.error_message || undefined}>
                    失败
                  </Badge>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
