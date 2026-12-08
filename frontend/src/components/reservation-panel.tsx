import { CheckCircle2, CreditCard, Loader2 } from "lucide-react";

import type { Reservation } from "@/api";
import { HoldCountdown } from "@/components/hold-countdown";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Separator } from "@/components/ui/separator";

type Props = {
  selectedLabels: string[];
  email: string;
  onEmailChange: (value: string) => void;
  onReserve: () => void;
  reserving: boolean;
  reservation: Reservation | null;
  onConfirm: () => void;
  confirming: boolean;
};

export function ReservationPanel(p: Props) {
  if (p.reservation?.status === "confirmed") {
    return (
      <Card className="border-primary/40 lg:sticky lg:top-20" aria-live="polite">
        <CardHeader className="justify-items-center text-center">
          <CheckCircle2 className="size-12 text-primary" aria-hidden />
          <CardTitle className="text-xl">Biletlerin hazır!</CardTitle>
          <CardDescription>Onay e-postası yolda. İyi eğlenceler.</CardDescription>
        </CardHeader>
      </Card>
    );
  }

  if (p.reservation) {
    return (
      <Card className="lg:sticky lg:top-20" aria-live="polite">
        <CardHeader>
          <CardTitle>Koltukların ayrıldı</CardTitle>
          <CardDescription>
            {p.reservation.seat_ids.length} koltuk 10 dakika boyunca senin. Süre dolmadan onayla.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <HoldCountdown expiresAt={p.reservation.expires_at} />
        </CardContent>
        <CardFooter>
          <Button className="w-full" size="lg" onClick={p.onConfirm} disabled={p.confirming}>
            {p.confirming ? (
              <Loader2 className="size-4 animate-spin" aria-hidden />
            ) : (
              <CreditCard className="size-4" aria-hidden />
            )}
            {p.confirming ? "Ödeme alınıyor…" : "Öde ve onayla"}
          </Button>
        </CardFooter>
      </Card>
    );
  }

  const count = p.selectedLabels.length;
  return (
    <Card className="lg:sticky lg:top-20">
      <CardHeader>
        <CardTitle>Seçimin</CardTitle>
        <CardDescription>
          {count === 0 ? "Haritadan koltuk seç." : `${count} koltuk seçildi`}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form
          id="reserve-form"
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            p.onReserve();
          }}
        >
          <div className="flex min-h-6 flex-wrap gap-1.5">
            {p.selectedLabels.map((label) => (
              <Badge key={label}>{label}</Badge>
            ))}
          </div>
          <Separator />
          <div className="space-y-2">
            <Label htmlFor="email">E-posta</Label>
            <Input
              id="email"
              type="email"
              required
              autoComplete="email"
              placeholder="sen@ornek.com"
              value={p.email}
              onChange={(e) => p.onEmailChange(e.target.value)}
            />
          </div>
        </form>
      </CardContent>
      <CardFooter>
        <Button
          type="submit"
          form="reserve-form"
          className="w-full"
          size="lg"
          disabled={count === 0 || p.reserving}
        >
          {p.reserving && <Loader2 className="size-4 animate-spin" aria-hidden />}
          {p.reserving ? "Ayrılıyor…" : "Rezerve et"}
        </Button>
      </CardFooter>
    </Card>
  );
}