import { categoryNames, dateLabel, statusNames, timeLabel, type RecruitInput } from '../../shared/model'

export type ShareData = {
  title: string
  path: string
  public?: Pick<RecruitInput, 'time_type' | 'start_at' | 'end_at' | 'time_note' | 'category'> & {
    seeking?: boolean
    sessions?: { start_at: string; end_at: string }[]
    place: string
    deadline: string
    role?: string
    status: string
    remaining_count?: number
  }
}
export function shareContent(data: ShareData) {
  const url = new URL(data.path, location.origin).href
  const p = data.public
  const status = p
    ? p.seeking && p.status === 'OPEN' ? '个人求组队' : (statusNames[p.status] || p.status) + (p.status === 'OPEN' ? ' · 缺 ' + p.remaining_count + ' 人' : '')
    : ''
  const facts = p
    ? [
        (categoryNames[p.category] || '组队') + ' · ' + p.place,
        timeLabel(p),
        p.role ? '意向角色 · ' + p.role : '',
        (p.seeking ? '求组队截止 ' : '招募截止 ') + dateLabel(p.deadline, true),
      ].filter(Boolean)
    : []
  const lines = [data.title, status, ...facts, url].filter(Boolean)
  return { url, status, facts, text: lines.join('\n') }
}

export async function makePoster(data: ShareData) {
  const { toCanvas } = await import('qrcode')
  const { url, status, facts } = shareContent(data)
  const logo = new Image()
  logo.src = import.meta.env.BASE_URL + 'brand/lumate.svg'
  const qr = document.createElement('canvas')
  await Promise.all([
    logo.decode(),
    toCanvas(qr, url, {
      errorCorrectionLevel: 'M',
      width: 368,
      margin: 4,
      color: { dark: '#052f2b', light: '#ffffff' },
    }),
  ])
  const canvas = document.createElement('canvas')
  canvas.width = 960
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('浏览器暂时无法生成图片，请复制链接。')
  const font = (size: number, bold = false) =>
    (bold ? '700 ' : '500 ') + size + 'px "Microsoft YaHei","PingFang SC",sans-serif'
  function wrap(text: string, size: number, bold = false) {
    ctx!.font = font(size, bold)
    const lines: string[] = []
    let line = ''
    for (const ch of text.replace(/\s+/g, ' ')) {
      if (line && ctx!.measureText(line + ch).width > 788) {
        lines.push(line)
        line = ''
      }
      line += ch
    }
    if (line) lines.push(line)
    return lines
  }
  const heading = wrap(data.title, 57, true)
  const details = facts.flatMap((line) => wrap(line, 34))
  // Lay out the complete copy first. Long titles and overnight activities
  // increase the height instead of colliding with the QR quiet zone.
  const footer = Math.max(680, 318 + heading.length * 82 + details.length * 56)
  canvas.height = footer + 516
  ctx.fillStyle = '#f0f6ed'
  ctx.fillRect(0, 0, 960, canvas.height)
  ctx.fillStyle = '#073e36'
  ctx.beginPath()
  ctx.roundRect(36, 36, 888, footer - 12, 36)
  ctx.fill()
  ctx.drawImage(logo, 80, 80, 82, 82)
  ctx.fillStyle = '#ffffff'
  ctx.font = font(45, true)
  ctx.fillText('麓伴', 178, 139)
  if (status) {
    ctx.fillStyle = '#d7f4a9'
    ctx.font = font(33, true)
    ctx.textAlign = 'right'
    ctx.fillText(status, 868, 136)
    ctx.textAlign = 'left'
  }
  ctx.fillStyle = '#ffffff'
  ctx.font = font(57, true)
  let y = 268
  for (const row of heading) {
    ctx.fillText(row, 82, y)
    y += 82
  }
  ctx.fillStyle = '#dbebe4'
  ctx.font = font(34)
  for (const row of details) {
    ctx.fillText(row, 84, y + 12)
    y += 56
  }
  ctx.drawImage(qr, 296, footer + 48)
  ctx.fillStyle = '#073e36'
  ctx.textAlign = 'center'
  ctx.font = font(29, true)
  ctx.fillText('扫码查看招募', 480, footer + 452)
  ctx.fillStyle = '#496b60'
  ctx.font = font(22)
  ctx.fillText('生成于 ' + dateLabel(new Date().toISOString(), true) + ' · 北京时间', 480, footer + 490)
  return canvas.toDataURL('image/png')
}
