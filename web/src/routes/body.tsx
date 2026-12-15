import { BodyRouteContent } from "@/views/Body";

// 纯文本全文页（#/s/$id/body/$seq）：带 Bearer 头取全文后显示（页面路由，不直接链到 API）。
export default function BodyRoute() {
  return <BodyRouteContent />;
}
