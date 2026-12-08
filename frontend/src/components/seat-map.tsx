import { X } from "lucide-react";

import type { Seat } from "@/api";
import { cn } from "@/lib/utils";

type Props = {
  seats: Seat[];
  selected: number[];
  locked: boolean; // rezervasyon varken secim kilitli
  onToggle: (id: number) => void;
};

// "C7" -> satir "C"; backend koltuklari zaten sirali gonderiyor
function groupByRow(seats: Seat[]): [string, Seat[]][] {
  const rows = new Map<string, Seat[]>();
  for (const seat of seats) {
    const row = seat.label.match(/^[A-Z]+/)?.[0] ?? "?";
    rows.set(row, [...(rows.get(row) ?? []), seat]);
  }
  return [...rows.entries()];
}

export function SeatMap({ seats, selected, locked, onToggle }: Props) {
  return (
    <div className="rounded-xl border bg-card p-4 sm:p-6">
      {/* Sahne */}
      <div className="mx-auto mb-8 w-4/5">
        <div className="h-2 rounded-full bg-stage shadow-[0_6px_24px_-4px] shadow-stage/60" />
        <p className="mt-2 text-center text-xs font-medium tracking-[0.3em] text-muted-foreground uppercase">
          Sahne
        </p>
      </div>

      <div
        role="group"
        aria-label="Koltuk haritası"
        className="space-y-1.5 overflow-x-auto sm:space-y-2"
      >
        {groupByRow(seats).map(([row, rowSeats]) => (
          <div key={row} className="flex items-center justify-center gap-1 sm:gap-2">
            <span className="w-4 shrink-0 text-xs font-semibold text-muted-foreground" aria-hidden>
              {row}
            </span>

            {rowSeats.map((seat) => {
              const taken = seat.status !== "available";
              const isSelected = selected.includes(seat.id);
              return (
                <button
                  key={seat.id}
                  type="button"
                  disabled={taken || locked}
                  aria-pressed={isSelected}
                  aria-label={taken ? `${seat.label}, dolu` : seat.label}
                  onClick={() => onToggle(seat.id)}
                  className={cn(
                    // koltuk sekli: ustu yuvarlak, alti duz
                    "grid size-6 place-items-center rounded-t-lg rounded-b-sm text-[10px] font-medium transition sm:size-9 sm:text-xs",
                    "focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-card focus-visible:outline-none",
                    !taken &&
                      !isSelected &&
                      "bg-seat-available hover:bg-primary/25 motion-safe:hover:-translate-y-0.5",
                    isSelected &&
                      "bg-primary text-primary-foreground shadow-md shadow-primary/30 motion-safe:scale-105",
                    taken && "cursor-not-allowed bg-seat-taken text-muted-foreground/60",
                    locked && !taken && !isSelected && "cursor-not-allowed opacity-50",
                  )}
                >
                  {taken ? <X className="size-3" aria-hidden /> : seat.label.replace(/^[A-Z]+/, "")}
                </button>
              );
            })}

            <span
              className="hidden w-4 shrink-0 text-right text-xs font-semibold text-muted-foreground sm:inline"
              aria-hidden
            >
              {row}
            </span>
          </div>
        ))}
      </div>

      <Legend />
    </div>
  );
}

function Legend() {
  const items = [
    { label: "Boş", swatch: "bg-seat-available" },
    { label: "Seçili", swatch: "bg-primary" },
    { label: "Dolu", swatch: "bg-seat-taken" },
  ];
  return (
    <ul className="mt-6 flex justify-center gap-5 text-sm text-muted-foreground">
      {items.map((item) => (
        <li key={item.label} className="flex items-center gap-2">
          <span className={cn("size-4 rounded-t-md rounded-b-sm", item.swatch)} aria-hidden />
          {item.label}
        </li>
      ))}
    </ul>
  );
}