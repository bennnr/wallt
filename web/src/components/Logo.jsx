export default function Logo({ size = 40, withWordmark = true, compact = false, subtitle = '' }) {
  return (
    <div className={`brand${compact ? ' brand-compact' : ''}`}>
      <img src="/logo.svg" width={size} height={size} alt="" className="brand-mark" aria-hidden="true" />
      {withWordmark ? (
        <div className="brand-copy">
          <span className="brand-word">wallt</span>
          {subtitle ? <span className="brand-sub">{subtitle}</span> : null}
        </div>
      ) : null}
    </div>
  )
}
