'use strict'
// Offline, display-only hints. Never rewrite a node name, change a strategy
// or contact a location service to identify a server.
const LumaRegions = (() => {
  const rows = [
    ['HK', '中国香港', '香港|港岛|港島|hong kong|hongkong|hkg'],
    ['TW', '中国台湾', '台湾|台灣|臺灣|台北|臺北|高雄|taiwan|taipei|tpe'],
    ['MO', '中国澳门', '澳门|澳門|macao|macau'],
    ['JP', '日本', '日本|东京|東京|大阪|名古屋|japan|tokyo|osaka|nrt|kix|hnd|jpn'],
    ['SG', '新加坡', '新加坡|狮城|獅城|新国|新國|singapore|sgp|sin'],
    [
      'US',
      '美国',
      '美国|美國|美西|美东|美東|洛杉矶|洛杉磯|纽约|紐約|圣何塞|西雅图|旧金山|芝加哥|united states|usa|los angeles|new york|seattle|san jose|san francisco|lax|sea|sfo|sjc|nyc',
    ],
    ['KR', '韩国', '韩国|韓國|首尔|首爾|korea|seoul|icn|kor'],
    ['GB', '英国', '英国|英國|伦敦|倫敦|uk|united kingdom|england|london|lhr'],
    ['DE', '德国', '德国|德國|法兰克福|德意志|germany|frankfurt|fra'],
    ['FR', '法国', '法国|法國|巴黎|france|paris|cdg'],
    ['NL', '荷兰', '荷兰|荷蘭|阿姆斯特丹|netherlands|amsterdam|ams'],
    ['CA', '加拿大', '加拿大|温哥华|溫哥華|多伦多|多倫多|canada|vancouver|toronto|yvr|yyz'],
    ['AU', '澳大利亚', '澳大利亚|澳大利亞|澳洲|悉尼|雪梨|墨尔本|australia|sydney|syd|melbourne'],
    ['CN', '中国大陆', '中国大陆|中國大陸|大陆|内地|上海|北京|深圳|广州|china|shanghai|beijing'],
    ['RU', '俄罗斯', '俄罗斯|俄羅斯|莫斯科|russia|moscow'],
    ['IN', '印度', '印度|孟买|india|mumbai'],
    ['MY', '马来西亚', '马来西亚|馬來西亞|吉隆坡|malaysia|kuala lumpur'],
    ['ID', '印度尼西亚', '印度尼西亚|印度尼西亞|印尼|雅加达|indonesia|jakarta'],
    ['VN', '越南', '越南|河内|vietnam|hanoi'],
    ['TH', '泰国', '泰国|泰國|曼谷|thailand|bangkok'],
    ['PH', '菲律宾', '菲律宾|菲律賓|马尼拉|philippines|manila'],
    ['TR', '土耳其', '土耳其|伊斯坦布尔|turkey|istanbul'],
    ['AE', '阿联酋', '阿联酋|阿聯酋|迪拜|杜拜|uae|dubai'],
    ['BR', '巴西', '巴西|圣保罗|brazil|sao paulo'],
    ['AR', '阿根廷', '阿根廷|argentina'],
    ['MX', '墨西哥', '墨西哥|mexico'],
    ['ZA', '南非', '南非|south africa'],
    ['NZ', '新西兰', '新西兰|紐西蘭|新西蘭|new zealand'],
    ['ES', '西班牙', '西班牙|马德里|spain|madrid'],
    ['IT', '意大利', '意大利|義大利|米兰|italy|milan'],
    ['CH', '瑞士', '瑞士|苏黎世|switzerland|zurich'],
    ['SE', '瑞典', '瑞典|sweden|stockholm'],
    ['FI', '芬兰', '芬兰|芬蘭|finland|helsinki'],
    ['PL', '波兰', '波兰|波蘭|poland|warsaw'],
    ['IE', '爱尔兰', '爱尔兰|愛爾蘭|ireland|dublin'],
    ['IL', '以色列', '以色列|israel'],
    ['UA', '乌克兰', '乌克兰|烏克蘭|ukraine'],
    ['PT', '葡萄牙', '葡萄牙|portugal'],
    ['BE', '比利时', '比利时|比利時|belgium'],
    ['AT', '奥地利', '奥地利|奧地利|austria'],
  ]
  const labels = new Map(rows.map(([code, name]) => [code, name]))
  const names = new Map()
  for (const [code, name, aliases] of rows) {
    for (const alias of [code.toLowerCase(), name, ...aliases.split('|')]) names.set(alias, code)
  }
  const choices = [...names.keys()].sort((a, b) => b.length - a.length)
  // Match whole Latin tokens, including airport codes with trailing numbers.
  const latin = choices.filter((a) => /^[a-z]/.test(a)).join('|')
  const chinese = choices.filter((a) => !/^[a-z]/.test(a)).join('|')
  const re = new RegExp('(' + chinese + ')|(?:^|[^a-z])(' + latin + ')(?![a-z])')
  const flag = /[🇦-🇿]{2}/u
  const display =
    typeof Intl.DisplayNames === 'function'
      ? new Intl.DisplayNames('zh-CN', { type: 'region', fallback: 'none' })
      : null
  function label(code) {
 if(typeof document!=='undefined' && document.documentElement.lang==='en'){
 if(code==='?')return 'Unknown'
 if(code==='-')return 'Groups & built-ins'
 return typeof Intl.DisplayNames==='function'?new Intl.DisplayNames(['en'],{type:'region'}).of(code):code
 }
    if (code === '?') return '未识别地区'
    if (code === '-') return '策略与内置项'
    return labels.get(code) || display?.of(code) || code
  }
  function of(node) {
    if (!node.eligible) return '-'
    const name = node.name.normalize('NFKC').toLowerCase()
    const match = name.match(flag)
    if (match) {
      const code = Array.from(match[0], (c) =>
        String.fromCharCode(c.codePointAt(0) - 0x1f1e6 + 65),
      ).join('')
      if (labels.has(code) || display?.of(code)) return code
    }
    const part = re.exec(name)
    return part ? names.get(part[1] || part[2]) || '?' : '?'
  }
  return { of, label }
})()
if (typeof module !== 'undefined') module.exports = LumaRegions
