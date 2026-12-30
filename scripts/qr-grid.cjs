// Render actual symbols with no external image or QR service. Repeating the
// right-hand symbol exercises deduplication independently of the detector.
module.exports = async (page, duplicate = true) => page.evaluate(async (sources) => {
  const canvas = document.createElement('canvas')
  const ctx = canvas.getContext('2d')
  canvas.width = canvas.height = 640
  ctx.fillStyle = 'white'
  ctx.fillRect(0, 0, 640, 640)
  ctx.imageSmoothingEnabled = false
  for (const [index, src] of sources.entries()) {
    const img = new Image()
    img.src = src
    await img.decode()
    ctx.save()
    ctx.translate(index % 2 * 320 + 160, Math.floor(index / 2) * 320 + 160)
    ctx.rotate(index ? 0.12 : 0)
    ctx.drawImage(img, -135, -135, 270, 270)
    ctx.restore()
  }
  return canvas.toDataURL('image/png')
}, [require('./vless-qr.cjs'), ...Array(duplicate ? 2 : 1).fill(require('./qr-subscription.cjs').image)])
