/**
 * Квадрат из середины фото, ужатый до нужного размера. Снимок с телефона весит 5–10 МБ,
 * а на экране занимает сотню пикселей — и сервер такой не примет.
 */
export async function squarePhoto(file: Blob, size = 512): Promise<Blob> {
  const image = await createImageBitmap(file, { imageOrientation: 'from-image' })
  try {
    const side = Math.min(image.width, image.height)
    const out = Math.min(size, side)
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = out
    const g = canvas.getContext('2d')
    if (!g) throw new Error('canvas недоступен')
    g.fillStyle = '#fff' // у PNG с прозрачностью в JPEG иначе будет чёрный фон
    g.fillRect(0, 0, out, out)
    g.drawImage(image, (image.width - side) / 2, (image.height - side) / 2, side, side, 0, 0, out, out)
    return await new Promise<Blob>((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('фото не сохранилось'))), 'image/jpeg', 0.86))
  } finally {
    image.close()
  }
}
