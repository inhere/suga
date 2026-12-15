// 文案字典（设计：文案集中在 i18n 字典里，一期中文）。
// 枚举标签、HTTP 错误码提示与界面通用句子都在这里；组件不写死中文句子。

export const zh = {
  appTitle: "suga web",
  authInvalid: "这个页面的访问凭据已失效，请重新运行 suga web 并打开它打印的地址",
  loading: "加载中…",
  retry: "重试",
  refresh: "刷新",
  copy: "复制",
  copied: "已复制",
  close: "关闭",
  cancel: "取消",
  confirm: "确认",
  emptyNoSessions: "这个目录还没有 suga 会话。点“新会话”开始，或在终端运行 suga chat。",
  emptyNoIssues: "这个会话没有记录到错误。",
  list: {
    searchPlaceholder: "搜索会话",
    newSession: "新会话",
    filterStatus: "状态",
    filterOrigin: "来源",
    showAgents: "显示子 agent 会话",
    onlyErrors: "只看有错误的会话",
  },
  views: {
    conversation: "对话",
    timeline: "时间线",
    issues: "问题",
    context: "上下文",
    analysis: "分析",
    env: "环境",
  },
  status: {
    running: "运行中",
    need: "等你回答",
    idle: "空闲",
    done: "完成",
    fail: "失败",
    archived: "已归档",
  },
  origin: {
    chat: "chat",
    run: "run",
    acp: "acp",
    agent: "agent",
    sdk: "sdk",
    web: "web",
  },
  host: {
    none: "无宿主",
    web_self: "网页（本页）",
    chat: "终端 chat",
    web_other: "另一个 suga web",
    acp: "ACP",
  },
  turnSource: {
    keyboard: "键盘",
    send: "suga send",
    task: "后台任务",
    followup: "排队的消息",
    stop_hook: "Stop hook",
    prompt: "prompt",
  },
  phase: {
    idle: "空闲",
    turn: "运行中",
    waiting: "等你回答",
    stop_wait: "等待停止",
  },
  optionLabel: {
    "approval.allow_once": "允许一次",
    "approval.allow_always": "总是允许",
    "approval.reject_once": "拒绝一次",
    "approval.reject_always": "总是拒绝",
    "persist.project": "写入项目规则文件",
    "persist.user": "写入用户规则文件",
    "persist.session": "只存在本会话（默认）",
    "memory.allow_once": "确认写入",
    "memory.reject_once": "不写入",
  },
  optionCategory: {
    allow_once: "allow",
    allow_always: "allow",
    reject_once: "reject",
    reject_always: "reject",
    choice: "choice",
  } as Record<string, "allow" | "reject" | "choice">,
  issueCategory: {
    tool_failed: "工具失败",
    shell_exit: "工具失败",
    model_failed: "模型调用失败",
    model_retry: "模型重试",
    denial: "拒绝",
    interrupted: "中断",
    other: "其他",
  },
  errors: {
    bad_request: "请求格式不对",
    invalid_reply: "回答不在可选项里",
    invalid_request: "请求无效",
    unauthorized: "这个页面的访问凭据已失效，请重新运行 suga web 并打开它打印的地址",
    forbidden_host: "请求的 Host 不被允许",
    forbidden_origin: "跨源请求被拒绝",
    not_found: "找不到请求的资源",
    host_changed: "这个会话的宿主已经变化，请刷新后再试",
    input_busy: "正在处理上一条输入，请稍后再发",
    session_busy: "这个会话正被其他进程使用，稍后再试",
    cwd_missing: "会话目录已不存在",
    answered: "这个待答项已回答或已取消",
    not_web_self: "这个会话不在本页运行",
    not_takeover_target: "这个会话不能接到网页",
    takeover_busy: "终端正在运行回合，结束后再接",
    body_too_large: "请求内容超过大小上限",
    queue_full: "这个会话的待处理消息已满，等当前回合结束后再发",
    internal: "服务端出错了",
    delivery_failed: "投递失败",
    registry_unavailable: "暂时读不到运行中的会话列表，请稍后重试",
  } as Record<string, string>,
  notices: {
    connected: "已连接实时更新",
    reconnecting: "连接断开，正在重连",
    authFailed: "访问凭据已失效",
  },
} as const;

export type Zh = typeof zh;

/** 按错误码取中文文案；未知码回退到服务端原文或通用提示。 */
export function errorMessage(code: string | undefined, fallback?: string): string {
  if (code && zh.errors[code]) return zh.errors[code];
  return fallback || zh.errors.internal;
}

/** 按要求：Question.Options 的 Label 是 i18n 键，前端翻译；未知键原样显示。 */
export function optionLabel(label: string): string {
  return (zh.optionLabel as Record<string, string>)[label] ?? label;
}

export function hostLabel(kind: string): string {
  return (zh.host as Record<string, string>)[kind] ?? kind;
}

export function statusLabel(status: string): string {
  return (zh.status as Record<string, string>)[status] ?? status;
}

export function originLabel(origin: string): string {
  return (zh.origin as Record<string, string>)[origin] ?? origin;
}

export function turnSourceLabel(src: string): string {
  return (zh.turnSource as Record<string, string>)[src] ?? src;
}
