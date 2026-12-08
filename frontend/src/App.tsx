import { useState } from "react";

import { AppHeader } from "@/components/app-header";
import { EventList } from "@/components/event-list";
import { EventPage } from "@/components/event-page";

// Router yok: secili etkinlik varsa koltuk sayfasi, yoksa liste
export default function App() {
  const [eventId, setEventId] = useState<number | null>(null);

  return (
    <div className="min-h-screen bg-background text-foreground">
      <AppHeader />
      <main className="mx-auto max-w-5xl px-4 py-8">
        {eventId === null ? (
          <EventList onSelect={setEventId} />
        ) : (
          <EventPage key={eventId} eventId={eventId} onBack={() => setEventId(null)} />
        )}
      </main>
    </div>
  );
}
