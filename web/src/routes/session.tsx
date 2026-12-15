import { useParams, useSearch } from "@tanstack/react-router";
import { zh } from "@/i18n/zh";

// 会话详情路由（#/s/$id/$view）的占位骨架；T17 接入会话头与各视图组件。
export default function SessionRoute() {
  const { id, view } = useParams({ strict: false }) as { id?: string; view?: string };
  const search = useSearch({ strict: false }) as { ev?: string };
  const label = view ? (zh.views as Record<string, string>)[view] ?? view : "";
  return (
    <main id="main" className="p-4">
      <h1 className="text-base font-semibold">{id}</h1>
      <p className="text-sm text-ink-2">
        {label}
        {search.ev ? ` · ev ${search.ev}` : ""}
      </p>
    </main>
  );
}
