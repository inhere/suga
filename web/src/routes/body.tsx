import { useParams } from "@tanstack/react-router";

// 纯文本全文页（#/s/$id/body/$seq）：带 Bearer 头取全文后显示（T17 接入 useEntryBody）。
export default function BodyRoute() {
  const { id, seq } = useParams({ strict: false }) as { id?: string; seq?: string };
  return (
    <main id="main" className="p-4 font-mono text-sm">
      <p>
        {id} · #{seq}
      </p>
      <pre className="mt-2 whitespace-pre-wrap rounded-panel border border-border bg-sunken p-3" />
    </main>
  );
}
