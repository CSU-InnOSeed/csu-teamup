const MiB = 1024 * 1024

function encode(canvas: HTMLCanvasElement, type: string, quality?: number) {
  return new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob?.size) resolve(blob)
      else reject(new Error('浏览器无法处理这张图片，请降低分辨率后重试。'))
    }, type, quality)
  })
}

export async function prepareImage(file: File, purpose: string, signal?: AbortSignal) {
  signal?.throwIfAborted()
  if (!['image/jpeg', 'image/png'].includes(file.type))
    throw new Error('「' + file.name + '」格式不受支持，请转换为 JPG 或 PNG 后再上传。')
  if (file.size > 20 * MiB) throw new Error('「' + file.name + '」超过 20 MB，请选择较小的原图。')

  const avatar = purpose === 'AVATAR'
  const detailed = purpose === 'VERIFICATION' || purpose === 'CONTACT'
  const edge = avatar ? 1024 : detailed ? 4096 : 2560
  const limit = (avatar ? 5 : 10) * MiB
  const image = new Image()
  const url = URL.createObjectURL(file)
  const canvas = document.createElement('canvas')
  const cancel = () => image.removeAttribute('src')
  signal?.addEventListener('abort', cancel)
  try {
    image.src = url
    try {
      await image.decode()
    } catch {
      signal?.throwIfAborted()
      throw new Error('无法读取「' + file.name + '」，请选择完整的 JPG 或 PNG 图片。')
    }
    const { naturalWidth: width, naturalHeight: height } = image
    const longest = Math.max(width, height)
    if (longest <= edge && file.size <= limit) return file

    // 始终从原图绘制。先保留尺寸，只有调整质量仍超限才缩小。
    for (const scale of [1, 0.8, 0.6]) {
      signal?.throwIfAborted()
      const ratio = Math.min(1, edge / longest) * scale
      canvas.width = Math.max(1, Math.round(width * ratio))
      canvas.height = Math.max(1, Math.round(height * ratio))
      const ctx = canvas.getContext('2d')
      if (!ctx) throw new Error('浏览器无法处理图片，请更换浏览器后重试。')
      ctx.imageSmoothingQuality = 'high'
      ctx.drawImage(image, 0, 0, canvas.width, canvas.height)
      if (file.type === 'image/png' && scale === 1) {
        const png = await encode(canvas, 'image/png')
        signal?.throwIfAborted()
        if (png.size <= limit) return new File([png], file.name, { type: png.type })
      }
      // 透明背景的证明截图和二维码转换为 JPEG 时使用白底。
      ctx.globalCompositeOperation = 'destination-over'
      ctx.fillStyle = '#fff'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
      for (const quality of detailed ? [0.95, 0.89, 0.82] : [0.9, 0.8]) {
        const jpg = await encode(canvas, 'image/jpeg', quality)
        signal?.throwIfAborted()
        if (jpg.size <= limit)
          return new File([jpg], file.name.replace(/\.[^.]+$/, '') + '.jpg', { type: jpg.type })
      }
    }
    throw new Error('图片处理后仍然过大，请裁去无关区域后重新上传。')
  } finally {
    signal?.removeEventListener('abort', cancel)
    URL.revokeObjectURL(url)
    canvas.width = canvas.height = 0
  }
}
