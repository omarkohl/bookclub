import { useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

export type HelpTopic =
  "phases" | "nominations" | "voting" | "backlog" | "login";

/** Moves the text left if it would go past the right edge of the screen. */
function keepOnScreen(el: HTMLElement | null) {
  if (!el) return;
  const margin = 16;
  const over =
    el.getBoundingClientRect().right +
    margin -
    document.documentElement.clientWidth;
  if (over > 0) el.style.left = `${-over}px`;
}

/** A "?" button that shows a short explanation below it. */
export function Help({ topic }: { topic: HelpTopic }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLSpanElement>(null);
  const id = useId();

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    const onClick = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("mousedown", onClick);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("mousedown", onClick);
    };
  }, [open]);

  return (
    <span ref={ref} className="relative -top-[0.12em] inline-flex align-middle">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-label={t("help.button", { title: t(`help.${topic}.title`) })}
        aria-expanded={open}
        aria-controls={id}
        className="ml-1.5 inline-flex h-5 w-5 items-center justify-center rounded-full border border-stone-300 text-xs font-semibold text-stone-500 transition-colors hover:bg-stone-100 focus:outline-none focus:ring-2 focus:ring-stone-400 focus:ring-offset-2"
      >
        ?
      </button>
      {open && (
        <span
          ref={keepOnScreen}
          id={id}
          role="note"
          className="absolute left-0 top-7 z-10 block w-72 max-w-[calc(100vw-2rem)] rounded-lg border border-stone-200 bg-white p-3 text-left text-sm font-normal leading-relaxed text-stone-600 shadow-lg"
        >
          {t(`help.${topic}.text`)}
        </span>
      )}
    </span>
  );
}
