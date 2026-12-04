import { useEffect, useState } from "react";
import { Coins, Hourglass } from "lucide-react";
import { useTranslation } from "react-i18next";
import { formatBeijingTime } from "../utils/time";

function useCountdownRemaining(until: string): string {
  const target = Date.parse(until);
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const start = Date.now();
    setNow(start);
    if (!Number.isFinite(target) || target <= start) return;
    const tick = () => {
      const next = Date.now();
      setNow(next);
      if (next >= target) clearInterval(id);
    };
    const id = setInterval(tick, 1000);
    return () => clearInterval(id);
  }, [target]);
  const diff = Math.ceil((target - now) / 1000);
  if (!Number.isFinite(diff) || diff <= 0) return "";
  const hours = Math.floor(diff / 3600);
  const minutes = Math.floor((diff % 3600) / 60);
  const seconds = diff % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  if (hours) return `${hours}h ${pad(minutes)}m ${pad(seconds)}s`;
  if (minutes) return `${minutes}m ${pad(seconds)}s`;
  return `${seconds}s`;
}

// UsingCreditsBadge follows the rate-limit badge: the account still shows as rate limited
// (the usage window really is full), and this badge says "credits are standing in for the
// limit, so the account still takes part in scheduling".
// The backend using_credits flag already evaluates every precondition (both switches, a real
// balance right now, a really full window); this component only displays it and never
// recomputes, so the two sides cannot drift apart.
export function UsingCreditsBadge({
  account,
}: {
  account: { using_credits?: boolean };
}) {
  const { t } = useTranslation();
  if (!account.using_credits) return null;
  // Icon only: the balance is already shown in the badge under the email, so repeating it
  // here is redundant and would stretch the gap between "rate limited | 7d" and the
  // countdown. The meaning is carried by title / aria-label.
  return (
    <span
      className="inline-flex size-5 shrink-0 items-center justify-center rounded-md border border-teal-500/30 bg-teal-500/10 text-teal-700 dark:text-teal-300"
      title={t("accounts.usingCreditsBadgeTooltip")}
      aria-label={t("accounts.usingCreditsBadge")}
    >
      <Coins className="size-3" />
    </span>
  );
}

// Cooldown countdown component
export function CooldownTimer({ until }: { until: string }) {
  const remaining = useCountdownRemaining(until);
  const title = formatBeijingTime(until);

  if (!remaining) return null;
  return (
    <span
      className="inline-flex h-6 min-w-[112px] shrink-0 items-center justify-center gap-1.5 rounded-full bg-amber-50 px-2 text-[11px] font-mono leading-none tabular-nums text-amber-700 ring-1 ring-inset ring-amber-200/70 dark:bg-amber-950/40 dark:text-amber-300 dark:ring-amber-400/20"
      title={title}
    >
      <Hourglass className="size-3 shrink-0" aria-hidden="true" />
      {remaining}
    </span>
  );
}
