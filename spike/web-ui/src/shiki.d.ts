// shiki 的语言与主题模块按路径直接引入（只打进用到的），补一个类型声明
declare module "shiki/langs/*.mjs" {
  const lang: import("shiki/core").LanguageRegistration[];
  export default lang;
}
declare module "shiki/themes/*.mjs" {
  const theme: import("shiki/core").ThemeRegistrationRaw;
  export default theme;
}
