"use client"

import useSWR from "swr"
import LinearProgress from "@mui/material/LinearProgress"
import Paper from "@mui/material/Paper"
import Stack from "@mui/material/Stack"
import Typography from "@mui/material/Typography"
import { authenticatedFetcher } from "@/lib/api"
import type { QuotaResponse, QuotaUsage } from "@/lib/types"
import { ErrorState, LoadingState } from "@/components/ui-kit"

/**
 * 使用量のバー1本(8割を超えたら、黄色にする)。
 *
 * @param props.label 項目名。
 * @param props.usage 使用量と上限。
 * @param props.unit 単位(例: " MB")。
 */
function Meter({ label, usage, unit = "" }: { label: string; usage: QuotaUsage; unit?: string }) {
  // 上限が 0 のときは、割り算しない。
  const ratio = usage.limit > 0 ? Math.min(100, (usage.used / usage.limit) * 100) : 0
  return (
    <div>
      <div className="row" style={{ justifyContent: "space-between", flexWrap: "nowrap" }}><span>{label}</span><span className="mono mut">{usage.used.toLocaleString()}{unit} / {usage.limit.toLocaleString()}{unit}</span></div>
      <LinearProgress variant="determinate" value={ratio} color={ratio >= 80 ? "warning" : "primary"} aria-label={label} sx={{ mt: 1, height: 6, borderRadius: 3 }} />
    </div>
  )
}

/**
 * クォータの画面(自分の上限と使用量)。
 *
 * @param props.refreshInterval 自動更新の間隔(ミリ秒)。
 */
export function QuotaView({ refreshInterval }: { refreshInterval: number }) {
  const { data, error, mutate } = useSWR<QuotaResponse>("/api/v1/quota", authenticatedFetcher, { refreshInterval, revalidateOnFocus: true })
  if (error && !data) return <ErrorState message="クォータを取得できませんでした。" onRetry={() => void mutate()} />
  if (!data) return <LoadingState />
  return (
    <div className="ws">
      <Typography variant="h5" component="h1" sx={{ fontWeight: 400, mb: 2 }}>クォータ</Typography>
      <div className="grid g2">
        <Paper variant="outlined" sx={{ p: 2.5, borderRadius: "8px" }}>
          <Typography variant="subtitle1" component="h2" sx={{ fontWeight: 500, mb: 2 }}>リソース</Typography>
          <Stack spacing={2.5}>
            <Meter label="プロジェクト" usage={data.projects} />
            <Meter label="デプロイ" usage={data.deploys} />
            <Meter label="ボリューム" usage={data.volumes} />
            <Meter label="ボリュームの合計容量" usage={data.volumeTotalMB} unit=" MB" />
          </Stack>
        </Paper>
        <div className="col">
          <Paper variant="outlined" sx={{ p: 2.5, borderRadius: "8px" }}>
            <Typography variant="subtitle1" component="h2" sx={{ fontWeight: 500, mb: 2 }}>スペックごとのデプロイ</Typography>
            <Stack spacing={2.5}>
              {Object.entries(data.deploysBySpec).map(([spec, usage]) => <Meter key={spec} label={spec} usage={usage} />)}
            </Stack>
          </Paper>
          <Paper variant="outlined" sx={{ p: 2.5, borderRadius: "8px" }}>
            <dl className="kv" style={{ margin: 0 }}>
              <div><dt>ボリューム 1つの上限</dt><dd className="mono">{data.maxVolumeSizeMB.toLocaleString()} MB</dd></div>
              <div><dt>レプリカの上限</dt><dd className="mono">{data.maxReplicas}</dd></div>
            </dl>
          </Paper>
        </div>
      </div>
    </div>
  )
}
