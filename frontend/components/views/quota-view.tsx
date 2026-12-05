"use client"

import useSWR from "swr"
import Container from "@cloudscape-design/components/container"
import Header from "@cloudscape-design/components/header"
import KeyValuePairs from "@cloudscape-design/components/key-value-pairs"
import ProgressBar from "@cloudscape-design/components/progress-bar"
import SpaceBetween from "@cloudscape-design/components/space-between"
import { authenticatedFetcher } from "@/lib/api"
import type { QuotaResponse, QuotaUsage } from "@/lib/types"
import { ErrorState, LoadingState } from "@/components/ui-kit"

/**
 * 使用量のバー1本。
 *
 * @param props.label 項目名。
 * @param props.usage 使用量と上限。
 * @param props.unit 単位(例: " MB")。
 */
function Meter({ label, usage, unit = "" }: { label: string; usage: QuotaUsage; unit?: string }) {
  // 上限が 0 のときは、割り算しない。
  const ratio = usage.limit > 0 ? Math.min(100, (usage.used / usage.limit) * 100) : 0
  // 使用量と上限は、バーの下に出す。
  return <ProgressBar label={label} value={ratio} additionalInfo={`${usage.used.toLocaleString()}${unit} / ${usage.limit.toLocaleString()}${unit}`} />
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
      <SpaceBetween size="l">
        <Header variant="h1">クォータ</Header>
        <div className="grid g2">
          <Container header={<Header variant="h2">リソース</Header>}>
            <SpaceBetween size="m">
              <Meter label="プロジェクト" usage={data.projects} />
              <Meter label="デプロイ" usage={data.deploys} />
              <Meter label="ボリューム" usage={data.volumes} />
              <Meter label="ボリュームの合計容量" usage={data.volumeTotalMB} unit=" MB" />
            </SpaceBetween>
          </Container>
          <div className="col">
            <Container header={<Header variant="h2">スペックごとのデプロイ</Header>}>
              <SpaceBetween size="m">
                {Object.entries(data.deploysBySpec).map(([spec, usage]) => <Meter key={spec} label={spec} usage={usage} />)}
              </SpaceBetween>
            </Container>
            <Container>
              <KeyValuePairs columns={2} items={[{ label: "ボリューム 1つの上限", value: `${data.maxVolumeSizeMB.toLocaleString()} MB` }, { label: "レプリカの上限", value: String(data.maxReplicas) }]} />
            </Container>
          </div>
        </div>
      </SpaceBetween>
    </div>
  )
}
