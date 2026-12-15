// 主题：默认跟随系统 prefers-color-scheme，可手动切到深色/浅色；偏好随端口保存在 localStorage。
// 端口每次启动可能不同，换端口即回到默认（设计“启动与鉴权”第 2 条）。

export type ThemeMode = "system" | "dark" | "light";
export type ResolvedTheme = "dark" | "light";

const MODE_KEY = "suga.theme.mode";

/** 当前页面的端口（无端口时按协议给默认值），用于按端口区分存储键。 */
export function currentPort(loc: Pick<Location, "port" | "protocol"> = window.location): string {
  if (loc.port) return loc.port;
  return loc.protocol === "https:" ? "443" : "80";
}

export function themeStorageKey(port: string = currentPort()): string {
  return `${MODE_KEY}.${port}`;
}

/** 读保存的主题模式；没有或非法时返回 system。 */
export function getStoredThemeMode(port: string = currentPort()): ThemeMode {
  try {
    const v = window.localStorage.getItem(themeStorageKey(port));
    if (v === "dark" || v === "light" || v === "system") return v;
  } catch {
    // localStorage 不可用时按默认处理
  }
  return "system";
}

export function setStoredThemeMode(mode: ThemeMode, port: string = currentPort()): void {
  try {
    window.localStorage.setItem(themeStorageKey(port), mode);
  } catch {
    // 忽略存储失败
  }
}

/** 按系统配色解析最终主题。system 跟随系统，手动模式不受系统影响。 */
export function resolveTheme(mode: ThemeMode, systemPrefersDark: boolean): ResolvedTheme {
  if (mode === "dark" || mode === "light") return mode;
  return systemPrefersDark ? "dark" : "light";
}

export function systemPrefersDark(win: Pick<Window, "matchMedia"> = window): boolean {
  try {
    return win.matchMedia("(prefers-color-scheme: dark)").matches;
  } catch {
    return true;
  }
}

export function applyResolvedTheme(theme: ResolvedTheme, root: HTMLElement = document.documentElement): void {
  root.dataset.theme = theme;
  root.style.colorScheme = theme;
}

/** 应用主题到 DOM，返回解析后的主题。 */
export function applyThemeMode(
  mode: ThemeMode,
  opts: { win?: Window; root?: HTMLElement } = {},
): ResolvedTheme {
  const win = opts.win ?? window;
  const root = opts.root ?? document.documentElement;
  const resolved = resolveTheme(mode, systemPrefersDark(win));
  applyResolvedTheme(resolved, root);
  return resolved;
}

export interface ThemeController {
  getMode(): ThemeMode;
  getResolved(): ResolvedTheme;
  setMode(mode: ThemeMode): void;
  dispose(): void;
}

/**
 * 页面启动时调用：读取当前端口保存的模式，立即应用并监听系统配色变化
 * （只有 system 模式下系统变化才重新应用）。手动切换调用 setMode。
 */
export function initTheme(opts: { win?: Window; root?: HTMLElement; port?: string } = {}): ThemeController {
  const win = opts.win ?? window;
  const root = opts.root ?? document.documentElement;
  const port = opts.port ?? currentPort(win.location);
  let mode = getStoredThemeMode(port);
  let resolved = applyThemeMode(mode, { win, root });

  let media: MediaQueryList | undefined;
  const onSystemChange = () => {
    if (mode === "system") resolved = applyThemeMode(mode, { win, root });
  };
  try {
    media = win.matchMedia("(prefers-color-scheme: dark)");
    media.addEventListener?.("change", onSystemChange);
  } catch {
    // 没有 matchMedia（测试或老环境）时只在切换时应用
  }

  return {
    getMode: () => mode,
    getResolved: () => resolved,
    setMode(next: ThemeMode) {
      mode = next;
      setStoredThemeMode(next, port);
      resolved = applyThemeMode(next, { win, root });
    },
    dispose() {
      media?.removeEventListener?.("change", onSystemChange);
    },
  };
}
