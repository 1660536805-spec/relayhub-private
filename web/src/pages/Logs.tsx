// RelayHub 私用版 - 调用日志（分页）

import { useCallback, useEffect, useState } from "react";
import { apiListLogs } from "../api";
import type { LogEntry } from "../types";
import { LogsTable } from "./Dashboard";
import { Button, Card, Empty, Loading } from "../components/ui";
import { fmtNum } from "../utils";

const PAGE_SIZE = 50;

export function LogsPage() {
  const [logs, setLogs] = useState<LogEntry[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [offset, setOffset] = useState(0);
  const [total, setTotal] = useState<number | null>(null);

  const load = useCallback(async () => {
    setError(null);
    setLogs(null);
    try {
      const list = await apiListLogs(PAGE_SIZE, offset);
      setLogs(list || []);
      // 如果本页满 50 且没有更少，估算还有更多
      if ((list || []).length === PAGE_SIZE) {
        setTotal(null); // 未知总数，靠边界判断
      } else {
        setTotal(offset + (list || []).length);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "加载失败");
    }
  }, [offset]);

  useEffect(() => {
    load();
  }, [load]);

  const page = Math.floor(offset / PAGE_SIZE) + 1;
  const hasMore = logs !== null && logs.length === PAGE_SIZE;
  const hasPrev = offset > 0;

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>调用日志</h1>
          <div className="desc">每次下游调用的详细记录（令牌 / 渠道 / 模型 / 成本 / 延迟）</div>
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

      <Card title="日志列表" pad={false}>
        {logs === null ? (
          <Loading text="加载日志中..." />
        ) : logs.length === 0 ? (
          <Empty text="该页暂无日志" />
        ) : (
          <LogsTable logs={logs} />
        )}

        <div className="pager">
          <span>
            {logs ? `显示 ${fmtNum(offset + 1)}–${fmtNum(offset + logs.length)} 条` : ""}
            {total !== null ? ` / 共 ${fmtNum(total)} 条` : ""}
          </span>
          <div className="row gap-sm">
            <Button
              size="sm"
              variant="ghost"
              disabled={!hasPrev}
              onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
            >
              ← 上一页
            </Button>
            <span className="muted nowrap">第 {page} 页</span>
            <Button
              size="sm"
              variant="ghost"
              disabled={!hasMore}
              onClick={() => setOffset(offset + PAGE_SIZE)}
            >
              下一页 →
            </Button>
          </div>
        </div>
      </Card>
    </div>
  );
}
