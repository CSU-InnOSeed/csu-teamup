export function Pager({
  offset,
  count,
  hasNext = count >= 20,
  setOffset,
}: {
  offset: number
  count: number
  hasNext?: boolean
  setOffset: (value: number) => void
}) {
  if (!offset && !hasNext) return null
  return (
    <div className="spread" aria-label="分页">
      <button className="button" disabled={!offset} onClick={() => setOffset(Math.max(0, offset - 20))}>
        上一页
      </button>
      <small>第 {offset / 20 + 1} 页</small>
      <button className="button" disabled={!hasNext} onClick={() => setOffset(offset + 20)}>
        下一页
      </button>
    </div>
  )
}
