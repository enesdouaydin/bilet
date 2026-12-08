import { useQuery } from "@tanstack/react-query";
import { CalendarDays, ChevronRight } from "lucide-react";

import { api } from "@/api";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";

const dateFormat = new Intl.DateTimeFormat("tr-TR", { dateStyle: "full", timeStyle: "short" });

export function EventList({ onSelect }: { onSelect: (id: number) => void }) {
  const events = useQuery({ queryKey: ["events"], queryFn: api.getEvents });

  return (
    <section>
      <h1 className="text-3xl font-bold tracking-tight">Etkinlikler</h1>
      <p className="mt-1 text-muted-foreground">Koltuğunu seç, 10 dakika boyunca senin için ayıralım.</p>

      {events.isError && (
        <Alert variant="destructive" className="mt-6">
          <AlertTitle>Etkinlikler yüklenemedi</AlertTitle>
          <AlertDescription>Bağlantını kontrol edip sayfayı yenile.</AlertDescription>
        </Alert>
      )}

      <div className="mt-6 grid gap-4 sm:grid-cols-2">
        {events.isPending &&
          Array.from({ length: 2 }, (_, i) => <Skeleton key={i} className="h-44 rounded-xl" />)}

        {events.data?.map((event) => (
          <Card
            key={event.id}
            className="transition hover:shadow-lg hover:shadow-primary/10 motion-safe:hover:-translate-y-0.5"
          >
            <CardHeader>
              <CardTitle className="text-xl">{event.name}</CardTitle>
              <CardDescription className="flex items-center gap-1.5">
                <CalendarDays className="size-4" aria-hidden />
                {dateFormat.format(new Date(event.starts_at))}
              </CardDescription>
            </CardHeader>
            <CardFooter>
              <Button className="w-full" onClick={() => onSelect(event.id)}>
                Koltuk seç <ChevronRight className="size-4" aria-hidden />
              </Button>
            </CardFooter>
          </Card>
        ))}
      </div>

      {events.data?.length === 0 && (
        <p className="mt-10 text-center text-muted-foreground">Şu an satışta etkinlik yok.</p>
      )}
    </section>
  );
}