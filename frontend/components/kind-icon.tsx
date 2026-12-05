// リソースの種類ごとのアイコン(Octicons)。種類を見分けられるように、色は変える(deploy は紫、volume は黄、ingress は青、service は緑)。

import { DatabaseIcon, FileCodeIcon, GlobeIcon, PackageIcon, ServerIcon, type Icon } from "@primer/octicons-react"

/** リソースの種類。 */
export type Kind = "deploy" | "volume" | "ingress" | "service" | "configmap"

/** 種類ごとの Octicon。 */
const ICON: Record<Kind, Icon> = {
  deploy: PackageIcon,
  volume: DatabaseIcon,
  ingress: GlobeIcon,
  configmap: FileCodeIcon,
  service: ServerIcon,
}

/**
 * 色つきのアイコン(薄い色の角丸の四角に、同じ色の絵)。
 *
 * @param props.kind リソースの種類。
 * @param props.size 四角の大きさ(px)。既定は 32。
 */
export function KindIcon({ kind, size = 32 }: { kind: Kind; size?: number }) {
  const Octicon = ICON[kind]
  return (
    <span className={`kind-icon k-${kind}`} style={{ width: size, height: size }} aria-hidden="true">
      <Octicon size={Math.round(size * 0.5)} />
    </span>
  )
}
