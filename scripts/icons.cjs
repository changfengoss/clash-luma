// Rasterise Luma's own vector mark into native bundle resources.
const sharp = require('sharp')
const fs = require('fs')
function be(n) {
  const b = Buffer.alloc(4)
  b.writeUInt32BE(n)
  return b
}
async function build() {
  const ico = [],
    icns = []
  const types = {
    16: 'icp4',
    32: 'icp5',
    64: 'icp6',
    128: 'ic07',
    256: 'ic08',
    512: 'ic09',
    1024: 'ic10',
  }
  for (const size of [16, 24, 32, 48, 64, 128, 256, 512, 1024]) {
    const b = await sharp('cmd/luma/ui/mark.svg', { density: 2048 })
      .resize(size, size)
      .png()
      .toBuffer()
    if (size <= 256) ico.push([size, b])
    if (types[size]) icns.push(Buffer.concat([Buffer.from(types[size]), be(b.length + 8), b]))
  }
  const header = Buffer.alloc(6 + ico.length * 16)
  header.writeUInt16LE(1, 2)
  header.writeUInt16LE(ico.length, 4)
  let offset = header.length
  ico.forEach(([size, b], i) => {
    const j = 6 + i * 16
    header[j] = header[j + 1] = size % 256
    header.writeUInt16LE(1, j + 4)
    header.writeUInt16LE(32, j + 6)
    header.writeUInt32LE(b.length, j + 8)
    header.writeUInt32LE(offset, j + 12)
    offset += b.length
  })
  fs.writeFileSync('desktop/Luma.ico', Buffer.concat([header, ...ico.map((x) => x[1])]))
  fs.writeFileSync(
    'desktop/Luma.icns',
    Buffer.concat([Buffer.from('icns'), be(Buffer.concat(icns).length + 8), ...icns]),
  )
}
build().catch((err) => {
  console.error(err)
  process.exitCode = 1
})
