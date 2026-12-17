// Themes, trilingual UI text, 4 interception scenarios, mock telemetry, and proposed backend API schema

export const TONES = [
  { id: 'umbrella', name: { 'zh-Hans': 'Umbrella 实验室', 'zh-Hant': 'Umbrella 實驗室', en: 'Umbrella' }, a: '#d42a33', b: '#0a0a0b', mark: 'umbrella', icon: '/favicon-umbrella.svg', site: 'Umbrella' },
  { id: 'romance', name: { 'zh-Hans': 'Romance 玫瑰', 'zh-Hant': 'Romance 玫瑰', en: 'Romance' }, a: '#c13a66', b: '#fbf0f2', mark: 'rose', icon: '/favicon.svg', site: 'Rosélune' },
  { id: 'postmodern', name: { 'zh-Hans': 'Postmodern 波普', 'zh-Hant': 'Postmodern 波普', en: 'Postmodernism' }, a: '#2346d8', b: '#ffd23f', mark: 'confetti', icon: '/favicon-confetti.svg', site: 'Rosélune' },
  { id: 'time', name: { 'zh-Hans': 'Time 腕表', 'zh-Hant': 'Time 腕錶', en: 'Time' }, a: '#f2f4f8', b: '#020305', mark: 'rose', icon: '/favicon.svg', site: 'Rosélune' },
  { id: 'minecraft', name: { 'zh-Hans': 'Minecraft 方块', 'zh-Hant': 'Minecraft 方塊', en: 'Minecraft' }, a: '#5d9e34', b: '#6f4a2d', mark: 'pixel', icon: '/favicon-pixel.svg', site: 'Rosélune' },
  { id: 'stranding', name: { 'zh-Hans': 'Stranding 时间雨', 'zh-Hant': 'Stranding 時間雨', en: 'Stranding' }, a: '#3a74dc', b: '#0b0d0e', mark: 'bridge', icon: '/favicon-bridge.svg', site: 'Rosélune' },
  { id: 'ice', name: { 'zh-Hans': 'Ice 极夜冰蓝', 'zh-Hant': 'Ice 極夜冰藍', en: 'Ice' }, a: '#8cc0ff', b: '#07090d', mark: 'rose', icon: '/favicon.svg', site: 'Rosélune' },
  { id: 'celadon', name: { 'zh-Hans': 'Celadon 青瓷', 'zh-Hant': 'Celadon 青瓷', en: 'Celadon' }, a: '#98c6bc', b: '#111413', mark: 'rose', icon: '/favicon.svg', site: 'Rosélune' },
  { id: 'ink', name: { 'zh-Hans': 'Ink 墨宣', 'zh-Hant': 'Ink 墨宣', en: 'Ink' }, a: '#93bde3', b: '#13110f', mark: 'rose', icon: '/favicon.svg', site: 'Rosélune' },
  { id: 'paper', name: { 'zh-Hans': 'Paper 素纸', 'zh-Hant': 'Paper 素紙', en: 'Paper' }, a: '#2c6aa3', b: '#f3efe6', mark: 'rose', icon: '/favicon.svg', site: 'Rosélune' },
  { id: 'mist', name: { 'zh-Hans': 'Mist 晨雾', 'zh-Hant': 'Mist 晨霧', en: 'Mist' }, a: '#487d73', b: '#eef2f1', mark: 'rose', icon: '/favicon.svg', site: 'Rosélune' },
];

export const LANGS = [
  { id: 'zh-Hans', name: '简体中文' },
  { id: 'zh-Hant', name: '繁體中文' },
  { id: 'en', name: 'English' },
];

export const UI_TEXT = {
  'zh-Hans': {
    nav: { speedtest: '测速拦截', bittorrent: 'P2P / BT', region: '区域分流', quota: '流量上限' },
    ribbonLabel: '面板风格预览',
    hideRibbon: '收起风格栏',
    showRibbon: '切换面板风格',
    weatherTimefall: '时间雨',
    weatherClear: '晴谷',
    look: '外观风格',
    language: '界面语言',
    account: '当前账户',
    switchUser: '切换模拟用户',
    hello: (name) => `你好，${name}！`,
    helloSub: (plan, node, rtt) => `当前通过 ${node} (${rtt}) 接入 · 订阅计划：${plan}`,
    crumb: '访问控制 / 拦截诊断',
    btnBack: '返回上一页',
    btnPortal: '我的订阅页 (/me)',
    btnCopyDiag: '复制诊断信息',
    copied: '已复制到剪贴板',
    kpi1Label: '触发拦截目标',
    kpi2Label: '接入节点与协议',
    kpi3Label: '本月已用流量',
    kpi4Label: '在线设备与状态',
    onlineVal: (n, max) => `${n} / ${max} 台`,
    p1Num: '01', p1Title: '拦截原因与分流建议',
    p2Num: '02', p2Title: '本次请求与账户上下文',
    p3Num: '03', p3Title: '节点健康与 24h 流量趋势',
    p4Num: '04', p4Title: '证书警告说明与白名单申诉',
    bypassTitle: '客户端直连分流规则（建议添加到本地配置）',
    nodesTitle: '可用替代出口节点',
    devicesTitle: '当前活跃设备',
    chartTitle: '最近 24 小时个人用量 (MB/s 峰值)',
    availLabel: '近 30 天节点可用率',
    certHead: '关于刚才浏览器的「非私密连接」提示',
    certBody: '浏览器提示连接不安全是因为服务器无法出示目标网站的真实 HTTPS 证书，只能用拦截服务自身的证书将你引导至此页面。这是正常拦截行为——在其他任何正常网站看到此类警告时，切勿继续访问。',
    appealTitle: '认为此次拦截有误，或需要临时放行？',
    appealTypes: [
      { id: 'whitelist', title: '申请将该域名加入临时白名单', desc: '提交给管理员审核，通过后将在 24 小时内对该订阅生效' },
      { id: 'false_positive', title: '报告误判（非对应分类网站）', desc: '仅上报本次分类标识与触发规则，不包含你的浏览历史' },
      { id: 'quota_topup', title: '申请临时流量加倍 / 提前重置', desc: '若你急需恢复连接，可附带说明通知管理员' },
    ],
    appealPlaceholder: '可选：补充说明你访问该站点的用途或遇到的情况（最多 300 字）…',
    appealSubmit: '提交申诉工单',
    appealDoneTitle: (id) => `申诉工单 ${id} 已创建（模拟预览）`,
    appealDoneBody: '实际接入 POST /api/portal/block-appeal 后，工单将进入面板「审计与通知」队列，管理员审批结果会通过 Telegram / 订阅页同步给你。',
    appealReset: '再提交一条测试',
    kvKeys: {
      user: '当前账户',
      plan: '订阅计划',
      target: '拦截目标 (SNI)',
      category: '触发策略分类',
      node: '接入服务器',
      protocol: '传输协议',
      clientIp: '当前出口摘要',
      rule: '匹配规则标识',
      trace: '追踪编号 (Trace ID)',
      time: '拦截时刻',
      privacy: '隐私边界',
    },
    privacyVal: '零日志留存：仅展示本次会话摘要，未向外部转发任何请求头或 Cookie',
    apiSummary: '给后端开发的接口契约参考（GET /api/blocked/context · POST /api/portal/block-appeal）',
    apiCopy: '复制接口契约 JSON',
    footLeft: '独立交互预览原型 · 适配 Rosélune 全 11 套主题体系',
    footRight: '无真实用户数据上报 · 仅供前端交互与 API 字段设计参考',
    modalTitle: '切换模拟用户身份',
    modalUserLabel: '用户显示名称',
    modalPlanLabel: '订阅方案',
    modalApply: '应用并刷新问候语',
    modalCancel: '取消',
    presets: ['Jensen', 'Alice', 'Linnea'],
    plans: ['Pro · 200 GB / 月', 'Studio · 500 GB / 月', 'Lite · 50 GB / 月'],
    statusNormal: '连接正常',
    statusQuota: '流量已耗尽（自动暂停）',
  },
  'zh-Hant': {
    nav: { speedtest: '測速攔截', bittorrent: 'P2P / BT', region: '區域分流', quota: '流量上限' },
    ribbonLabel: '面板風格預覽',
    hideRibbon: '收起風格列',
    showRibbon: '切換面板風格',
    weatherTimefall: '時間雨',
    weatherClear: '晴谷',
    look: '外觀風格',
    language: '介面語言',
    account: '目前帳戶',
    switchUser: '切換模擬用戶',
    hello: (name) => `你好，${name}！`,
    helloSub: (plan, node, rtt) => `目前透過 ${node} (${rtt}) 接入 · 訂閱方案：${plan}`,
    crumb: '存取控制 / 攔截診斷',
    btnBack: '返回上一頁',
    btnPortal: '我的訂閱頁 (/me)',
    btnCopyDiag: '複製診斷資訊',
    copied: '已複製到剪貼簿',
    kpi1Label: '觸發攔截目標',
    kpi2Label: '接入節點與協定',
    kpi3Label: '本月已用流量',
    kpi4Label: '線上裝置與狀態',
    onlineVal: (n, max) => `${n} / ${max} 台`,
    p1Num: '01', p1Title: '攔截原因與分流建議',
    p2Num: '02', p2Title: '本次請求與帳戶上下文',
    p3Num: '03', p3Title: '節點健康與 24h 流量趨勢',
    p4Num: '04', p4Title: '憑證警告說明與白名單申訴',
    bypassTitle: '用戶端直連分流規則（建議加入本地設定）',
    nodesTitle: '可用替代出口節點',
    devicesTitle: '目前活躍裝置',
    chartTitle: '最近 24 小時個人用量 (MB/s 峰值)',
    availLabel: '近 30 天節點可用率',
    certHead: '關於剛才瀏覽器的「非私人連線」提示',
    certBody: '瀏覽器提示連線不安全是因為伺服器無法出示目標網站的真實 HTTPS 憑證，只能使用攔截服務自身的憑證將你引導至此頁面。這是正常攔截行為——在其他任何正常網站看到此類警告時，切勿繼續存取。',
    appealTitle: '認為此次攔截有誤，或需要臨時放行？',
    appealTypes: [
      { id: 'whitelist', title: '申請將該網域加入臨時白名單', desc: '提交給管理員審核，通過後將在 24 小時內對該訂閱生效' },
      { id: 'false_positive', title: '回報誤判（非對應分類網站）', desc: '僅上報本次分類標識與觸發規則，不包含你的瀏覽歷史' },
      { id: 'quota_topup', title: '申請臨時流量加倍 / 提前重置', desc: '若你急需恢復連線，可附帶說明通知管理員' },
    ],
    appealPlaceholder: '可選：補充說明你存取該站點的用途或遇到的情況（最多 300 字）…',
    appealSubmit: '提交申訴工單',
    appealDoneTitle: (id) => `申訴工單 ${id} 已建立（模擬預覽）`,
    appealDoneBody: '實際接入 POST /api/portal/block-appeal 後，工單將進入面板「稽核與通知」佇列，管理員審批結果會透過 Telegram / 訂閱頁同步給你。',
    appealReset: '再提交一筆測試',
    kvKeys: {
      user: '目前帳戶',
      plan: '訂閱方案',
      target: '攔截目標 (SNI)',
      category: '觸發策略分類',
      node: '接入伺服器',
      protocol: '傳輸協定',
      clientIp: '目前出口摘要',
      rule: '符合規則標識',
      trace: '追蹤編號 (Trace ID)',
      time: '攔截時刻',
      privacy: '隱私邊界',
    },
    privacyVal: '零日誌留存：僅展示本次工作階段摘要，未向外部轉發任何請求標頭或 Cookie',
    apiSummary: '給後端開發的介面契約參考（GET /api/blocked/context · POST /api/portal/block-appeal）',
    apiCopy: '複製介面契約 JSON',
    footLeft: '獨立互動預覽原型 · 適配 Rosélune 全 11 套主題體系',
    footRight: '無真實用戶資料上報 · 僅供前端互動與 API 欄位設計參考',
    modalTitle: '切換模擬用戶身分',
    modalUserLabel: '用戶顯示名稱',
    modalPlanLabel: '訂閱方案',
    modalApply: '套用並重新整理問候語',
    modalCancel: '取消',
    presets: ['Jensen', 'Alice', 'Linnea'],
    plans: ['Pro · 200 GB / 月', 'Studio · 500 GB / 月', 'Lite · 50 GB / 月'],
    statusNormal: '連線正常',
    statusQuota: '流量已耗盡（自動暫停）',
  },
  en: {
    nav: { speedtest: 'Speedtest', bittorrent: 'P2P / BT', region: 'Region Policy', quota: 'Quota Reached' },
    ribbonLabel: 'Panel Look Preview',
    hideRibbon: 'Hide bar',
    showRibbon: 'Switch look',
    weatherTimefall: 'Timefall',
    weatherClear: 'Clear Valley',
    look: 'Look',
    language: 'Language',
    account: 'Account',
    switchUser: 'Switch mock user',
    hello: (name) => `Hello, ${name}!`,
    helloSub: (plan, node, rtt) => `Connected via ${node} (${rtt}) · Plan: ${plan}`,
    crumb: 'Access Control / Block Diagnostics',
    btnBack: 'Go back',
    btnPortal: 'My subscription (/me)',
    btnCopyDiag: 'Copy diagnostics',
    copied: 'Copied to clipboard',
    kpi1Label: 'Blocked Target',
    kpi2Label: 'Inbound Node & Protocol',
    kpi3Label: 'Monthly Data Used',
    kpi4Label: 'Active Devices & State',
    onlineVal: (n, max) => `${n} / ${max} online`,
    p1Num: '01', p1Title: 'Why It Was Blocked & Routing Advice',
    p2Num: '02', p2Title: 'Session & Account Context',
    p3Num: '03', p3Title: 'Node Health & 24h Traffic',
    p4Num: '04', p4Title: 'Certificate Notice & Appeal',
    bypassTitle: 'Recommended Client Direct-Bypass Rules',
    nodesTitle: 'Recommended Alternative Nodes',
    devicesTitle: 'Connected Devices',
    chartTitle: 'Your Traffic Last 24 Hours (Peak MB/s)',
    availLabel: '30-Day Node Availability',
    certHead: 'About the browser "not private" warning',
    certBody: 'Your browser showed a privacy warning because the proxy server cannot present the target website’s own TLS certificate. It answered with this service’s block-page certificate solely to explain why the request stopped. Never bypass such a warning on any normal website.',
    appealTitle: 'Think this was blocked by mistake, or need an exception?',
    appealTypes: [
      { id: 'whitelist', title: 'Request temporary domain allowlist', desc: 'Queued for administrator review; applies to your subscription for 24h if approved' },
      { id: 'false_positive', title: 'Report a false-positive classification', desc: 'Sends only the matched category and rule tag — never your browsing history' },
      { id: 'quota_topup', title: 'Request temporary quota extension', desc: 'Notify the operator with a short note if you need immediate access restored' },
    ],
    appealPlaceholder: 'Optional note explaining what you were trying to reach (max 300 chars)…',
    appealSubmit: 'Submit appeal ticket',
    appealDoneTitle: (id) => `Appeal ticket ${id} submitted (mock preview)`,
    appealDoneBody: 'Once wired to POST /api/portal/block-appeal, this ticket goes into the panel Audit & Notifications queue and updates you via Telegram or /me.',
    appealReset: 'Submit another test',
    kvKeys: {
      user: 'Account',
      plan: 'Subscription',
      target: 'Target Host (SNI)',
      category: 'Policy Category',
      node: 'Edge Server',
      protocol: 'Transport',
      clientIp: 'Masked Client IP',
      rule: 'Matched Rule Tag',
      trace: 'Trace ID',
      time: 'Timestamp',
      privacy: 'Privacy Guarantee',
    },
    privacyVal: 'Zero request logging: headers, paths, and cookies are discarded immediately',
    apiSummary: 'Proposed Backend API Contract for Claude (GET /api/blocked/context · POST /api/portal/block-appeal)',
    apiCopy: 'Copy API Schema JSON',
    footLeft: 'Standalone Interactive Prototype · All 11 Rosélune Looks',
    footRight: 'Simulated client-side telemetry · Ready for backend API integration',
    modalTitle: 'Switch Mock User',
    modalUserLabel: 'Display Name',
    modalPlanLabel: 'Plan Tier',
    modalApply: 'Apply & Update Greeting',
    modalCancel: 'Cancel',
    presets: ['Jensen', 'Alice', 'Linnea'],
    plans: ['Pro · 200 GB / mo', 'Studio · 500 GB / mo', 'Lite · 50 GB / mo'],
    statusNormal: 'Active',
    statusQuota: 'Out of data (paused)',
  },
};

export const SCENARIOS = {
  speedtest: {
    id: 'speedtest',
    target: 'www.speedtest.net:443',
    ruleTag: 'sites-n4-443',
    node: 'Tokyo-01',
    rtt: '38 ms',
    protocol: 'VLESS + REALITY · TCP :443',
    usedGB: 42.8,
    quotaGB: 200,
    badgeTone: 'warn',
    copy: {
      'zh-Hans': {
        headline: (u) => `你好，${u} — 测速网站请求已被拦截`,
        cat: '测速服务 (speedtest)',
        reason: '本服务已对所有共享节点启用测速站屏蔽。一次多线程测速会在数秒内占满节点共享上行带宽，导致同节点其他用户的实时语音、远程桌面与视频卡顿。',
        subNote: '如果你只是想测试本地网络或查看当前节点延迟，建议改用客户端内置的 URL-Test 延迟测速，或在下方复制直连分流规则走本地宽带。',
        barsTitle: '瞬时带宽占用对比（共享出口公平使用模型）',
        bars: [
          { label: '多线程网页测速 (Speedtest / Fast)', val: '1,850 Mbps', pct: 95, tone: 'crit' },
          { label: '4K HDR 流媒体缓冲', val: '25 Mbps', pct: 18, tone: '' },
          { label: '日常网页 / SSH / 即时通讯', val: '4 Mbps', pct: 5, tone: 'good' },
        ],
      },
      'zh-Hant': {
        headline: (u) => `你好，${u} — 測速網站請求已被攔截`,
        cat: '測速服務 (speedtest)',
        reason: '本服務已對所有共用節點啟用測速站封鎖。一次多執行緒測速會在數秒內佔滿節點共用上行頻寬，導致同節點其他用戶的即時語音、遠端桌面與影片卡頓。',
        subNote: '如果你只是想測試本地網路或查看目前節點延遲，建議改用用戶端內建的 URL-Test 延遲測速，或在下方複製直連分流規則走本地寬頻。',
        barsTitle: '瞬時頻寬佔用對比（共用出口公平使用模型）',
        bars: [
          { label: '多執行緒網頁測速 (Speedtest / Fast)', val: '1,850 Mbps', pct: 95, tone: 'crit' },
          { label: '4K HDR 串流緩衝', val: '25 Mbps', pct: 18, tone: '' },
          { label: '日常網頁 / SSH / 即時通訊', val: '4 Mbps', pct: 5, tone: 'good' },
        ],
      },
      en: {
        headline: (u) => `Hello, ${u} — speed test traffic was blocked`,
        cat: 'Speed tests (speedtest)',
        reason: 'Speed testing websites are blocked across shared nodes. A multi-stream test saturates shared server bandwidth in seconds, causing jitter and buffering for everyone else on the same edge.',
        subNote: 'To check node responsiveness without consuming shared throughput, use your client’s built-in URL-Test latency probe or route speed tests directly over your local ISP using the rules below.',
        barsTitle: 'Peak Burst Comparison (Fair-Use Bandwidth Model)',
        bars: [
          { label: 'Multi-stream Web Speedtest', val: '1,850 Mbps', pct: 95, tone: 'crit' },
          { label: '4K HDR Streaming Burst', val: '25 Mbps', pct: 18, tone: '' },
          { label: 'Browsing / SSH / Messaging', val: '4 Mbps', pct: 5, tone: 'good' },
        ],
      },
    },
    rules: {
      'Sing-box': `{
  "route": {
    "rules": [
      {
        "domain_suffix": ["speedtest.net", "ookla.com", "fast.com", "speed.cloudflare.com"],
        "outbound": "direct"
      }
    ]
  }
}`,
      'Mihomo (Clash)': `rules:
  - DOMAIN-SUFFIX,speedtest.net,DIRECT
  - DOMAIN-SUFFIX,ookla.com,DIRECT
  - DOMAIN-SUFFIX,fast.com,DIRECT
  - DOMAIN-SUFFIX,speed.cloudflare.com,DIRECT`,
      'Surge': `[Rule]
DOMAIN-SUFFIX,speedtest.net,DIRECT
DOMAIN-SUFFIX,ookla.com,DIRECT
DOMAIN-SUFFIX,fast.com,DIRECT
DOMAIN-SUFFIX,speed.cloudflare.com,DIRECT`,
    },
    nodes: [
      { name: 'Tokyo-01 (当前)', proto: 'VLESS REALITY', rtt: '38 ms', load: '34%', status: 'good', note: '低延迟日常主力 · 禁止测速/BT' },
      { name: 'Singapore-02', proto: 'Hysteria2', rtt: '62 ms', load: '21%', status: 'good', note: '晚高峰稳定 · 适合流媒体' },
      { name: 'Frankfurt-01', proto: 'Trojan TLS', rtt: '158 ms', load: '18%', status: 'good', note: '欧洲直连出口 · 99.98% 在线' },
    ],
  },

  bittorrent: {
    id: 'bittorrent',
    target: 'tracker.opentrackr.org:1337',
    ruleTag: 'proto-bt-tcp-443',
    node: 'Tokyo-01',
    rtt: '38 ms',
    protocol: 'VLESS + REALITY · TCP :443',
    usedGB: 42.8,
    quotaGB: 200,
    badgeTone: 'crit',
    copy: {
      'zh-Hans': {
        headline: (u) => `你好，${u} — P2P / BitTorrent 流量已被拦截`,
        cat: 'P2P 与 BT 下载 (bittorrent)',
        reason: '当前接入节点 Tokyo-01 位于严格执行版权与滥用投诉（DMCA）的数据中心，检测到 BT Tracker 握手或 DHT 流量后已自动阻断，以防止整个服务器 IP 被机房封禁。',
        subNote: '如需下载 Linux 镜像或合法开源种子，请切换至标记为「允许 P2P」的欧洲节点（如 Amsterdam-P2P-01），或在下载客户端关闭代理。',
        barsTitle: '数据中心风险与连接并发对比',
        bars: [
          { label: 'BT / DHT 并发外连数', val: '420+ peers', pct: 92, tone: 'crit' },
          { label: '机房滥用投诉触发阈值', val: '1 次 DMCA', pct: 80, tone: 'warn' },
          { label: '常规 HTTPS 并发', val: '12 sockets', pct: 10, tone: 'good' },
        ],
      },
      'zh-Hant': {
        headline: (u) => `你好，${u} — P2P / BitTorrent 流量已被攔截`,
        cat: 'P2P 與 BT 下載 (bittorrent)',
        reason: '目前接入節點 Tokyo-01 位於嚴格執行版權與濫用投訴（DMCA）的資料中心，偵測到 BT Tracker 握手或 DHT 流量後已自動阻斷，以防止整台伺服器 IP 被機房封鎖。',
        subNote: '如需下載 Linux 映像檔或合法開源種子，請切換至標記為「允許 P2P」的歐洲節點（如 Amsterdam-P2P-01），或在下載用戶端關閉代理。',
        barsTitle: '資料中心風險與連線並發對比',
        bars: [
          { label: 'BT / DHT 並發外連數', val: '420+ peers', pct: 92, tone: 'crit' },
          { label: '機房濫用投訴觸發門檻', val: '1 次 DMCA', pct: 80, tone: 'warn' },
          { label: '常規 HTTPS 並發', val: '12 sockets', pct: 10, tone: 'good' },
        ],
      },
      en: {
        headline: (u) => `Hello, ${u} — P2P / BitTorrent traffic was blocked`,
        cat: 'P2P / BitTorrent (bittorrent)',
        reason: 'Tokyo-01 resides in a datacenter with strict anti-abuse and DMCA enforcement. BitTorrent tracker handshakes and DHT traffic are blocked here to protect the server IP from null-routing.',
        subNote: 'For open-source ISOs or legal torrents, switch to one of the P2P-enabled European exits below or bypass your download client in local routing.',
        barsTitle: 'Datacenter Abuse & Socket Profile',
        bars: [
          { label: 'BT / DHT Swarm Connections', val: '420+ peers', pct: 92, tone: 'crit' },
          { label: 'Provider Abuse Threshold', val: 'Strict DMCA', pct: 80, tone: 'warn' },
          { label: 'Normal HTTPS Concurrency', val: '12 sockets', pct: 10, tone: 'good' },
        ],
      },
    },
    rules: {
      'Sing-box': `{
  "route": {
    "rules": [
      { "protocol": "bittorrent", "outbound": "direct" },
      { "process_name": ["qBittorrent", "Transmission"], "outbound": "direct" }
    ]
  }
}`,
      'Mihomo (Clash)': `rules:
  - PROCESS-NAME,qbittorrent,DIRECT
  - PROCESS-NAME,Transmission,DIRECT
  - GEOSITE,category-public-tracker,DIRECT`,
      'Surge': `[Rule]
PROCESS-NAME,qBittorrent,DIRECT
PROCESS-NAME,Transmission,DIRECT
PROTOCOL,BT,DIRECT`,
    },
    nodes: [
      { name: 'Amsterdam-P2P-01', proto: 'WireGuard / VLESS', rtt: '149 ms', load: '27%', status: 'good', note: '允许开源 P2P · 10 Gbps 不限并发' },
      { name: 'Luxembourg-02', proto: 'AnyTLS', rtt: '154 ms', load: '15%', status: 'good', note: '隐私友好机房 · 支持合法 BT 分流' },
      { name: 'Tokyo-01 (当前)', proto: 'VLESS REALITY', rtt: '38 ms', load: '34%', status: 'warn', note: '仅限常规 Web/流媒体 · 禁止 P2P' },
    ],
  },

  region: {
    id: 'region',
    target: 'media-restricted.example:443',
    ruleTag: 'country-exit-hk-02',
    node: 'HongKong-BGP-02',
    rtt: '24 ms',
    protocol: 'Hysteria2 · UDP :8443',
    usedGB: 42.8,
    quotaGB: 200,
    badgeTone: 'accent',
    copy: {
      'zh-Hans': {
        headline: (u) => `你好，${u} — 该站点在当前出口地区不可用`,
        cat: '区域访问策略 (region)',
        reason: '你当前连接的节点 HongKong-BGP-02 已开启区域出站策略（或目标平台限制该机房地区访问）。为避免账号触发风控或风控波及同节点用户，此请求已在出口网关处拦截。',
        subNote: '请在你的代理客户端内将此服务分组切换为「日本 / 新加坡 / 美国住宅出口」节点，无需修改本地订阅链接。',
        barsTitle: '各区域节点对该服务解锁与风控状态',
        bars: [
          { label: 'US-West-01 (原生家宽出口)', val: '完整可用 · 0 风险', pct: 96, tone: 'good' },
          { label: 'Tokyo-01 (日区媒体出口)', val: '完整可用 · 低延迟', pct: 88, tone: 'good' },
          { label: 'HongKong-BGP-02 (当前)', val: '策略限制 · 已拦截', pct: 15, tone: 'crit' },
        ],
      },
      'zh-Hant': {
        headline: (u) => `你好，${u} — 該站點在目前出口地區不可用`,
        cat: '區域存取策略 (region)',
        reason: '你目前連線的節點 HongKong-BGP-02 已開啟區域出站策略（或目標平台限制該機房地區存取）。為避免帳號觸發風控或波及同節點用戶，此請求已在出口閘道處攔截。',
        subNote: '請在你的代理用戶端內將此服務分組切換為「日本 / 新加坡 / 美國住宅出口」節點，無需修改本地訂閱連結。',
        barsTitle: '各區域節點對該服務解鎖與風控狀態',
        bars: [
          { label: 'US-West-01 (原生家寬出口)', val: '完整可用 · 0 風險', pct: 96, tone: 'good' },
          { label: 'Tokyo-01 (日區媒體出口)', val: '完整可用 · 低延遲', pct: 88, tone: 'good' },
          { label: 'HongKong-BGP-02 (目前)', val: '策略限制 · 已攔截', pct: 15, tone: 'crit' },
        ],
      },
      en: {
        headline: (u) => `Hello, ${u} — restricted in current exit region`,
        cat: 'Region Policy (region)',
        reason: 'Your active exit HongKong-BGP-02 enforces outbound region rules for this destination (or the service blocks datacenter IPs in this region). The request was stopped before leaving the node to protect account standing.',
        subNote: 'Switch your client policy group to one of the unlocked residential/media exit nodes listed below.',
        barsTitle: 'Exit Region Compatibility Matrix',
        bars: [
          { label: 'US-West-01 (Residential Exit)', val: 'Unlocked · Clean IP', pct: 96, tone: 'good' },
          { label: 'Tokyo-01 (Media Optimized)', val: 'Unlocked · Low RTT', pct: 88, tone: 'good' },
          { label: 'HongKong-BGP-02 (Current)', val: 'Blocked by policy', pct: 15, tone: 'crit' },
        ],
      },
    },
    rules: {
      'Sing-box': `{
  "route": {
    "rules": [
      { "domain_suffix": ["media-restricted.example"], "outbound": "US-West-01" }
    ]
  }
}`,
      'Mihomo (Clash)': `rules:
  - DOMAIN-SUFFIX,media-restricted.example,US-West-01`,
      'Surge': `[Rule]
DOMAIN-SUFFIX,media-restricted.example,US-West-01`,
    },
    nodes: [
      { name: 'Tokyo-01', proto: 'VLESS REALITY', rtt: '38 ms', load: '34%', status: 'good', note: '已解锁日区流媒体与 AI 服务' },
      { name: 'US-West-01', proto: 'VLESS + Vision', rtt: '132 ms', load: '29%', status: 'good', note: '原生美西双 ISP 住宅出口' },
      { name: 'Singapore-02', proto: 'Hysteria2', rtt: '62 ms', load: '21%', status: 'good', note: '东南亚高速中转 · 低丢包' },
    ],
  },

  quota: {
    id: 'quota',
    target: 'any-destination:443',
    ruleTag: 'sub-out-of-data',
    node: 'Tokyo-01',
    rtt: '38 ms',
    protocol: 'VLESS + REALITY · TCP :443',
    usedGB: 200.0,
    quotaGB: 200,
    badgeTone: 'crit',
    copy: {
      'zh-Hans': {
        headline: (u) => `你好，${u} — 本月流量配额已用尽`,
        cat: '流量配额上限 (out-of-data)',
        reason: '你的订阅本月已消耗 200.0 GB / 200.0 GB（100%）。依据 Rosélune 规则，节点已自动暂停转发你的加密流量，但不会删除配置或吊销密钥。',
        subNote: '你的流量将在 2027-01-01 00:00（5 天后）自动重置并立即恢复连接；若需提前恢复，可打开 /me 订阅页查看账单或向管理员提交临时扩容申请。',
        barsTitle: '本月各设备流量消耗分布',
        bars: [
          { label: 'MacBook Pro (工作站 · 198.51.100.24)', val: '124.6 GB', pct: 62, tone: 'crit' },
          { label: 'iPhone 16 Pro (移动蜂窝)', val: '51.2 GB', pct: 26, tone: 'warn' },
          { label: 'iPad Air (家庭 Wi-Fi)', val: '24.2 GB', pct: 12, tone: 'good' },
        ],
      },
      'zh-Hant': {
        headline: (u) => `你好，${u} — 本月流量配額已用盡`,
        cat: '流量配額上限 (out-of-data)',
        reason: '你的訂閱本月已消耗 200.0 GB / 200.0 GB（100%）。依據 Rosélune 規則，節點已自動暫停轉發你的加密流量，但不會刪除設定或撤銷金鑰。',
        subNote: '你的流量將在 2027-01-01 00:00（5 天後）自動重置並立即恢復連線；若需提前恢復，可開啟 /me 訂閱頁查看帳單或向管理員提交臨時擴容申請。',
        barsTitle: '本月各裝置流量消耗分布',
        bars: [
          { label: 'MacBook Pro (工作站 · 198.51.100.24)', val: '124.6 GB', pct: 62, tone: 'crit' },
          { label: 'iPhone 16 Pro (行動網路)', val: '51.2 GB', pct: 26, tone: 'warn' },
          { label: 'iPad Air (家庭 Wi-Fi)', val: '24.2 GB', pct: 12, tone: 'good' },
        ],
      },
      en: {
        headline: (u) => `Hello, ${u} — monthly data quota reached`,
        cat: 'Quota Exhausted (out-of-data)',
        reason: 'Your subscription has used 200.0 GB of 200.0 GB (100%) this billing cycle. In accordance with Rosélune policy, nodes have paused forwarding your traffic without revoking your keys.',
        subNote: 'Service resumes automatically on 2027-01-01 00:00 (in 5 days) when your cycle resets. You can also request a temporary top-up below.',
        barsTitle: 'Monthly Consumption by Device',
        bars: [
          { label: 'MacBook Pro (198.51.100.24)', val: '124.6 GB', pct: 62, tone: 'crit' },
          { label: 'iPhone 16 Pro (Mobile)', val: '51.2 GB', pct: 26, tone: 'warn' },
          { label: 'iPad Air (Home Wi-Fi)', val: '24.2 GB', pct: 12, tone: 'good' },
        ],
      },
    },
    rules: {
      'Sing-box': `// 额度恢复前，如需正常访问本地与直连网站，建议在客户端暂时切换为 Direct 模式`,
      'Mihomo (Clash)': `# 额度重置时间：2027-01-01 00:00 (UTC+8)
# 重置后无需重新导入订阅，客户端将自动恢复连通`,
      'Surge': `# Monthly Quota Reset: 2027-01-01 00:00
# Switch Outbound Mode -> Direct temporarily if needed`,
    },
    nodes: [
      { name: 'Tokyo-01', proto: 'VLESS REALITY', rtt: '38 ms', load: '34%', status: 'good', note: '额度重置后自动恢复接入' },
      { name: 'Singapore-02', proto: 'Hysteria2', rtt: '62 ms', load: '21%', status: 'good', note: '额度重置后自动恢复接入' },
      { name: 'US-West-01', proto: 'VLESS + Vision', rtt: '132 ms', load: '29%', status: 'good', note: '额度重置后自动恢复接入' },
    ],
  },
};

export const DEVICES = [
  { name: 'MacBook Pro (macOS)', ip: '198.51.100.24', node: 'Tokyo-01', current: true, ago: '刚刚 · 当前会话' },
  { name: 'iPhone 16 Pro (Shadowrocket)', ip: '198.51.100.81', node: 'Tokyo-01', current: false, ago: '4 分钟前活跃' },
  { name: 'iPad Air (Surge)', ip: '198.51.100.109', node: 'Singapore-02', current: false, ago: '2 小时前活跃' },
];

// 30-day availability series (1=good, 2=warn, 3=crit)
export const STRIP_30D = [1, 1, 1, 1, 1, 1, 1, 1, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 1, 1, 1, 1, 1, 1, 1, 1];

// 24h peak throughput samples for SVG chart
export const TRAFFIC_24H = [0.4, 0.2, 0.1, 0.1, 0.2, 0.3, 0.8, 1.4, 2.6, 3.1, 2.2, 1.8, 3.9, 4.4, 2.9, 2.1, 3.4, 4.8, 5.2, 3.8, 2.9, 4.1, 3.2, 1.9];

export const API_CONTRACT_JSON = `{
  "GET /api/blocked/context?c={category}&token={optional_sub_token}": {
    "site": { "title": "Umbrella", "tone": "umbrella", "logo_mark": "umbrella" },
    "user": {
      "id": "sub_1042",
      "display_name": "Jensen",
      "plan": "Pro · 200 GB / 月",
      "used_bytes": 45956150067,
      "quota_bytes": 214748364800,
      "reset_at": 1798732800,
      "devices_online": 3,
      "device_limit": 5,
      "portal_url": "/me"
    },
    "interception": {
      "category": "speedtest",
      "target_host": "www.speedtest.net:443",
      "node_name": "Tokyo-01",
      "protocol": "vless-reality",
      "rule_tag": "sites-n4-443",
      "masked_ip": "198.51.100.24",
      "trace_id": "blk_9f3a7c2e",
      "timestamp": 1797421492
    },
    "recommended_nodes": [
      { "name": "Tokyo-01", "protocol": "VLESS REALITY", "rtt_ms": 38, "status": "good" }
    ]
  },
  "POST /api/portal/block-appeal": {
    "request": {
      "trace_id": "blk_9f3a7c2e",
      "kind": "whitelist | false_positive | quota_topup",
      "target_host": "www.speedtest.net",
      "note": "Need to verify enterprise CDN edge throughput"
    },
    "response": { "ticket_id": "APL-8492", "status": "queued" }
  }
}`;
