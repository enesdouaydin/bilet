import { useEffect, useState } from "react";

import { cn } from "@/lib/utils";

// backend'deki store.HoldDuration ile ayni olmali
const HOLD_SECONDS = 10 * 60;

function secondsLeft(expiresAt: string) {
  return Math.max(0, Math.ceil((new Date(expiresAt).getTime() - Date.now()) / 1000));
}

export function HoldCountdown({ expiresAt }: { expiresAt: string }) {
  const [left, setLeft] = useState(() => secondsLeft(expiresAt));

  useEffect(() => {
    // her seferinde expiresAt'ten hesapla: sekme arka planda yavaslasa da sure kaymaz
    const timer = setInterval(() => setLeft(secondsLeft(expiresAt)), 500);
    return () => clearInterval(timer);
  }, [expiresAt]);

  const urgent = left <= 60;
  const minutes = Math.floor(left / 60);
  const seconds = String(left % 60).padStart(2, "0");

  return (
    // aria-live="off": ekran okuyucu her saniye sureyi okumasin
    <div role="timer" aria-live="off" className="text-center">
      <p className={cn("text-4xl font-bold tabular-nums", urgent && "text-destructive")}>
        {minutes}:{seconds}
      </p>
      <p className="mt-1 text-sm text-muted-foreground">{left > 0 ? "kalan süre" : "Süre doldu"}</p>
      <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden>
        <div
          className={cn(
            "h-full rounded-full transition-[width] duration-500 ease-linear",
            urgent ? "bg-destructive" : "bg-primary",
          )}
          style={{ width: `${Math.min(100, (left / HOLD_SECONDS) * 100)}%` }}
        />
      </div>
    </div>
  );
}
