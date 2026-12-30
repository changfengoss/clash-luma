const assert = require('node:assert/strict')
const regions = require('../cmd/luma/ui/regions.js')
for (const [name, expected] of [
  ['🇯🇵 日本 东京 01', 'JP'],
  ['HK01', 'HK'],
  ['香港 IEPL', 'HK'],
  ['高速｜ＴＷ-02', 'TW'],
  ['日本-大阪-10', 'JP'],
  ['[US] x1.5', 'US'],
  ['India-01', 'IN'],
  ['印度尼西亚 02', 'ID'],
  ['🇸🇬 中转 香港', 'SG'],
  ['Hong Kong 04', 'HK'],
  ['Los Angeles', 'US'],
  ['HKG|专线', 'HK'],
  ['Dallas Business', '?'],
  ['RUSSIA', 'RU'],
  ['Bonus', '?'],
  ['未命名', '?'],
  ['无地区01', '?'],
])
  assert.equal(regions.of({ name, eligible: true }), expected, name)
assert.equal(regions.of({ name: '香港自动选择', eligible: false }), '-')
assert.equal(regions.label('JP'), '日本')
console.log('Regional aliases, flags, Unicode and fallback OK')
