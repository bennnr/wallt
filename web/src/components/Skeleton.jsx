export function Skeleton({ width, height = 16, radius = 8, className = '', style }) {
  return (
    <span
      className={`skeleton ${className}`}
      style={{ width: width || '100%', height, borderRadius: radius, ...style }}
      aria-hidden="true"
    />
  )
}

export function SkeletonCard({ lines = 3 }) {
  return (
    <div className="glass card skeleton-card" aria-hidden="true">
      <Skeleton width="42%" height={12} />
      <Skeleton width="66%" height={26} />
      {Array.from({ length: lines }).map((_, index) => (
        <Skeleton key={index} width={`${88 - index * 11}%`} height={11} />
      ))}
    </div>
  )
}

export function SkeletonRows({ rows = 5 }) {
  return (
    <div className="skeleton-rows" aria-hidden="true">
      {Array.from({ length: rows }).map((_, index) => (
        <div className="skeleton-row" key={index}>
          <Skeleton width={38} height={38} radius={12} />
          <div className="skeleton-row-copy">
            <Skeleton width={`${52 + ((index * 13) % 28)}%`} height={12} />
            <Skeleton width={`${28 + ((index * 9) % 24)}%`} height={10} />
          </div>
          <Skeleton width={78} height={14} />
        </div>
      ))}
    </div>
  )
}
