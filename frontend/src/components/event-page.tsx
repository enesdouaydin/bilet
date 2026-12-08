import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import { useRef, useState } from "react";
import { toast } from "sonner";

import { api, ApiError, type Reservation } from "@/api";
import { ReservationPanel } from "@/components/reservation-panel";
import { SeatMap } from "@/components/seat-map";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";

const MAX_SEATS = 6;

export function EventPage({ eventId, onBack }: { eventId: number; onBack: () => void }) {
  const queryClient = useQueryClient();
  const [selected, setSelected] = useState<number[]>([]);
  const [email, setEmail] = useState("");
  const [reservation, setReservation] = useState<Reservation | null>(null);

  // Bir "rezerve et" NIYETI icin tek anahtar: ag hatasinda ayni anahtarla tekrar denenir,
  // secim veya e-posta degisirse sifirlanir.
  const idempotencyKey = useRef<string | null>(null);

  const seats = useQuery({
    queryKey: ["seats", eventId],
    queryFn: () => api.getSeats(eventId),
    refetchInterval: 5_000, // baskalarinin aldigi koltuklari gormek icin
  });
  const refreshSeats = () => queryClient.invalidateQueries({ queryKey: ["seats", eventId] });

  const reserve = useMutation({
    mutationFn: api.createReservation,
    onSuccess: (r) => {
      setReservation(r);
      setSelected([]);
      idempotencyKey.current = null;
      refreshSeats();
      toast.success("Koltuklar 10 dakika boyunca senin");
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 409) {
        toast.error("Seçtiğin koltuklardan biri az önce alındı", {
          description: "Harita güncellendi, lütfen yeniden seç.",
        });
        setSelected([]);
        idempotencyKey.current = null;
        refreshSeats();
      } else if (err instanceof ApiError) {
        toast.error(err.message);
      } else {
        // ag hatasi: anahtari KORU, tekrar denemede ayni anahtar gider
        toast.error("Bağlantı sorunu", {
          description: "Tekrar deneyebilirsin, çift rezervasyon oluşmaz.",
        });
      }
    },
  });

  const confirm = useMutation({
    mutationFn: api.confirm,
    onSuccess: (r) => {
      setReservation(r);
      refreshSeats();
      toast.success("Ödeme alındı, biletlerin hazır!");
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 410) {
        toast.warning("Rezervasyon süresi doldu", { description: "Koltuklar serbest bırakıldı." });
        setReservation(null);
        refreshSeats();
      } else {
        toast.error(err.message);
      }
    },
  });

  function toggleSeat(id: number) {
    if (!selected.includes(id) && selected.length >= MAX_SEATS) {
      toast.info(`En fazla ${MAX_SEATS} koltuk seçebilirsin`);
      return;
    }
    idempotencyKey.current = null; // istek degisti -> yeni niyet
    setSelected((cur) => (cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id]));
  }

  function submit() {
    idempotencyKey.current ??= crypto.randomUUID();
    reserve.mutate({ eventId, seatIds: selected, email, idempotencyKey: idempotencyKey.current });
  }

  const selectedLabels =
    seats.data?.filter((s) => selected.includes(s.id)).map((s) => s.label) ?? [];

  return (
    <div>
      <Button variant="ghost" size="sm" className="mb-4 -ml-2" onClick={onBack}>
        <ArrowLeft className="size-4" aria-hidden /> Etkinlikler
      </Button>
      <h1 className="text-3xl font-bold tracking-tight">Koltuğunu seç</h1>
      <p className="mt-1 text-muted-foreground">En fazla {MAX_SEATS} koltuk seçebilirsin.</p>

      <div className="mt-6 grid gap-6 lg:grid-cols-[1fr_320px] lg:items-start">
        {seats.isPending && <Skeleton className="h-[440px] rounded-xl" />}
        {seats.isError && (
          <Alert variant="destructive">
            <AlertTitle>Koltuklar yüklenemedi</AlertTitle>
            <AlertDescription>Birkaç saniye sonra tekrar denenecek.</AlertDescription>
          </Alert>
        )}
        {seats.data && (
          <SeatMap
            seats={seats.data}
            selected={selected}
            locked={reservation !== null}
            onToggle={toggleSeat}
          />
        )}

        <ReservationPanel
          selectedLabels={selectedLabels}
          email={email}
          onEmailChange={(v) => {
            idempotencyKey.current = null;
            setEmail(v);
          }}
          onReserve={submit}
          reserving={reserve.isPending}
          reservation={reservation}
          onConfirm={() => reservation && confirm.mutate(reservation.id)}
          confirming={confirm.isPending}
        />
      </div>
    </div>
  );
}