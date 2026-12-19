import { useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  HelpCircle,
  Loader2,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  ShieldX,
  XCircle,
} from "lucide-react";
import { toast } from "sonner";
import { ApiError } from "@/lib/api";
import {
  useHostEnvCheck,
  type HostEnvCheckItem,
  type HostEnvCheckResult,
} from "@/hooks/use-hosts";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";

interface HostEnvCheckCardProps {
  hostId: string;
  hostStatus: string;
}

const checkStatusMeta: Record<
  HostEnvCheckItem["status"],
  {
    label: string;
    icon: typeof CheckCircle2;
    iconClass: string;
    badgeClass: string;
  }
> = {
  pass: {
    label: "通过",
    icon: CheckCircle2,
    iconClass: "text-emerald-600",
    badgeClass: "border-emerald-200 bg-emerald-50 text-emerald-700",
  },
  warn: {
    label: "警告",
    icon: AlertTriangle,
    iconClass: "text-amber-600",
    badgeClass: "border-amber-200 bg-amber-50 text-amber-700",
  },
  fail: {
    label: "异常",
    icon: XCircle,
    iconClass: "text-red-600",
    badgeClass: "border-red-200 bg-red-50 text-red-700",
  },
  unknown: {
    label: "未检测",
    icon: HelpCircle,
    iconClass: "text-slate-500",
    badgeClass: "border-slate-200 bg-slate-50 text-slate-600",
  },
};

function overallMeta(overall: HostEnvCheckResult["overall"]) {
  if (overall === "fail") {
    return {
      label: "发现异常",
      icon: ShieldX,
      iconClass: "text-red-600",
      boxClass: "border-red-200 bg-red-50 text-red-800",
    };
  }
  if (overall === "warn") {
    return {
      label: "存在警告",
      icon: ShieldAlert,
      iconClass: "text-amber-600",
      boxClass: "border-amber-200 bg-amber-50 text-amber-800",
    };
  }
  return {
    label: "环境正常",
    icon: ShieldCheck,
    iconClass: "text-emerald-600",
    boxClass: "border-emerald-200 bg-emerald-50 text-emerald-800",
  };
}

function formatCheckedAt(dateStr: string): string {
  const d = new Date(dateStr);
  if (Number.isNaN(d.getTime())) return dateStr;
  return d.toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

export function HostEnvCheckCard({
  hostId,
  hostStatus,
}: HostEnvCheckCardProps) {
  const mutation = useHostEnvCheck();
  const [lastError, setLastError] = useState<string | null>(null);
  const isRunning = hostStatus === "running";
  const result = mutation.data;

  function runCheck() {
    setLastError(null);
    mutation.mutate(hostId, {
      onError: (err) => {
        const msg =
          err instanceof ApiError
            ? err.parsedError()
            : err?.message || "环境检查请求失败";
        setLastError(msg);
        toast.error(msg);
      },
    });
  }

  const groups = result
    ? Array.from(new Set(result.checks.map((c) => c.group)))
    : [];

  return (
    <Card className="rounded-xl border-border/60 shadow-sm">
      <CardHeader className="flex flex-col gap-3 border-b border-border/40 px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-start gap-3">
          <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary/10">
            <ShieldCheck className="h-4 w-4 text-primary" />
          </div>
          <div>
            <CardTitle className="text-sm font-semibold">环境检查</CardTitle>
            <p className="mt-1 text-xs text-muted-foreground">
              检查出口 IP、DNS/IPv6、WebRTC/WebGL、时区、资源指纹与 sing-box
              传输配置，确认主机环境干净正常
            </p>
            <p className="mt-1 text-[11px] text-muted-foreground">
              如需手动复查，可进入 VNC
              浏览器打开 ipleak.net、ippure.com、ip.net.coffee
              检查出口 IP、DNS 与 WebRTC 泄漏
            </p>
          </div>
        </div>
        <Button
          size="sm"
          variant={result ? "outline" : "default"}
          className="h-9 shrink-0 gap-1.5"
          disabled={!isRunning || mutation.isPending}
          onClick={runCheck}
        >
          {mutation.isPending ? (
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
          ) : result ? (
            <RefreshCw className="h-3.5 w-3.5" />
          ) : (
            <ShieldCheck className="h-3.5 w-3.5" />
          )}
          {mutation.isPending
            ? "检查中..."
            : result
              ? "重新检查"
              : "开始检查"}
        </Button>
      </CardHeader>

      <CardContent className="space-y-4 p-5">
        {!isRunning && (
          <div className="rounded-md border border-dashed p-4 text-xs text-muted-foreground">
            主机运行中后才能执行环境检查。请先启动主机。
          </div>
        )}

        {lastError && (
          <div className="rounded-md border border-red-200 bg-red-50 p-3 text-xs text-red-700">
            检查失败：{lastError}
          </div>
        )}

        {mutation.isPending && (
          <div className="flex items-center gap-2 rounded-md border bg-muted/30 p-3 text-sm text-muted-foreground">
            <Loader2 className="h-4 w-4 animate-spin" />
            正在检查容器环境（包含网络探测，可能需要 10 秒左右）...
          </div>
        )}

        {!result && !mutation.isPending && isRunning && (
          <p className="text-xs text-muted-foreground">
            点击「开始检查」执行只读检测，不会修改容器配置。
          </p>
        )}

        {result && (
          <>
            <div
              className={`flex flex-wrap items-center gap-2 rounded-lg border px-3 py-2.5 ${overallMeta(result.overall).boxClass}`}
            >
              {(() => {
                const meta = overallMeta(result.overall);
                const Icon = meta.icon;
                return (
                  <Icon className={`h-4 w-4 shrink-0 ${meta.iconClass}`} />
                );
              })()}
              <span className="text-sm font-semibold">
                {overallMeta(result.overall).label}
              </span>
              <span className="text-xs">
                通过 {result.summary.pass} · 警告 {result.summary.warn} · 异常{" "}
                {result.summary.fail}
                {result.summary.unknown > 0
                  ? ` · 未检测 ${result.summary.unknown}`
                  : ""}
              </span>
              <span className="ml-auto font-mono text-[11px] text-muted-foreground">
                {result.container_name} · {formatCheckedAt(result.checked_at)}
              </span>
            </div>

            <div className="space-y-4">
              {groups.map((group) => (
                <div key={group} className="space-y-1.5">
                  <p className="text-xs font-semibold tracking-wide text-muted-foreground">
                    {group}
                  </p>
                  <div className="divide-y divide-border/50 overflow-hidden rounded-lg border border-border/60">
                    {result.checks
                      .filter((item) => item.group === group)
                      .map((item) => {
                        const meta =
                          checkStatusMeta[item.status] ??
                          checkStatusMeta.unknown;
                        const Icon = meta.icon;
                        return (
                          <div
                            key={item.id}
                            className="flex items-start gap-3 px-3 py-2.5"
                          >
                            <Icon
                              className={`mt-0.5 h-4 w-4 shrink-0 ${meta.iconClass}`}
                            />
                            <div className="min-w-0 flex-1">
                              <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                                <span className="text-sm font-medium">
                                  {item.title}
                                </span>
                                <span
                                  className={`inline-flex items-center rounded-full border px-1.5 py-0 text-[10px] font-medium ${meta.badgeClass}`}
                                >
                                  {meta.label}
                                </span>
                              </div>
                              <p className="mt-0.5 break-words text-xs text-foreground/90">
                                {item.summary}
                              </p>
                              {item.detail && (
                                <p className="mt-0.5 break-all whitespace-pre-wrap font-mono text-[11px] text-muted-foreground">
                                  {item.detail}
                                </p>
                              )}
                              {item.hint &&
                                (item.status === "warn" ||
                                  item.status === "fail") && (
                                  <p
                                    className={`mt-1 text-[11px] ${
                                      item.status === "fail"
                                        ? "text-red-600"
                                        : "text-amber-700"
                                    }`}
                                  >
                                    建议：{item.hint}
                                  </p>
                                )}
                            </div>
                          </div>
                        );
                      })}
                  </div>
                </div>
              ))}
            </div>
          </>
        )}
      </CardContent>
    </Card>
  );
}
