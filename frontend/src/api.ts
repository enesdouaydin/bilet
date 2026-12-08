export type SeatStatus = "available" | "held" | "sold";
export type Seat = { id: number; label: string; status: SeatStatus };
export type EventItem = { id: number; name: string; starts_at: string };
export type Reservation = {
  id: string;
  status: "pending" | "confirmed" | "expired";
  expires_at: string;
  seat_ids: number[];
};

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

type RequestOptions = {
  method?: "GET" | "POST";
  body?: unknown;
  headers?: Record<string, string>;
};

async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const res = await fetch(`/api${path}`, {
    method: opts.method ?? "GET",
    headers: { "Content-Type": "application/json", ...opts.headers },
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
  });
  if (!res.ok) {
    // Backend hatalari {"detail": "..."} seklinde doner
    const data = await res.json().catch(() => ({}));
    const detail = typeof data.detail === "string" ? data.detail : "Beklenmeyen bir hata oluştu";
    throw new ApiError(res.status, detail);
  }
  return res.json() as Promise<T>;
}

export const api = {
  getEvents: () => request<EventItem[]>("/events"),
  getSeats: (eventId: number) => request<Seat[]>(`/events/${eventId}/seats`),
  createReservation: (input: {
    eventId: number;
    seatIds: number[];
    email: string;
    idempotencyKey: string;
  }) =>
    request<Reservation>("/reservations", {
      method: "POST",
      headers: { "Idempotency-Key": input.idempotencyKey },
      body: { event_id: input.eventId, seat_ids: input.seatIds, email: input.email },
    }),
  confirm: (id: string) => request<Reservation>(`/reservations/${id}/confirm`, { method: "POST" }),
};