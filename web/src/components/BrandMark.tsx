import iconUrl from '../../../resources/icon.svg'

export function BrandMark({ size = 26 }: { size?: number }) {
  return (
    <img
      src={iconUrl}
      width={size}
      height={size}
      alt="阑山设备"
      className="shrink-0 select-none"
    />
  )
}
