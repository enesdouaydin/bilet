// Yaris testi: 200 kisi ayni anda AYNI koltugu almaya calisir. Tam 1 kisi kazanmali.
// Calistirma: go run ./cmd/racetest http://localhost:8000
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"
)

const workers = 200

type seat struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

func main() {
	base := "http://localhost:8000"
	if len(os.Args) > 1 {
		base = os.Args[1]
	}
	client := &http.Client{Timeout: 30 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: workers}}

	// 1) Bos bir koltuk bul
	resp, err := client.Get(base + "/api/events/1/seats")
	if err != nil {
		fmt.Println("API'ye ulasilamadi:", err)
		os.Exit(1)
	}
	var seats []seat
	_ = json.NewDecoder(resp.Body).Decode(&seats)
	resp.Body.Close()
	var target int64
	for _, s := range seats {
		if s.Status == "available" {
			target = s.ID
			break
		}
	}
	if target == 0 {
		fmt.Println("bos koltuk kalmadi")
		os.Exit(1)
	}
	fmt.Printf("hedef koltuk id=%d, %d es zamanli istek...\n", target, workers)

	// 2) Hepsini ayni anda baslat
	var wg sync.WaitGroup
	start := make(chan struct{})
	codes := make(chan int, workers)
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body, _ := json.Marshal(map[string]any{
				"event_id": 1, "seat_ids": []int64{target},
				"email": fmt.Sprintf("user%d@example.com", i),
			})
			req, _ := http.NewRequest("POST", base+"/api/reservations", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", randomKey()) // herkes FARKLI kisi
			<-start
			resp, err := client.Do(req)
			if err != nil {
				codes <- 0
				return
			}
			resp.Body.Close()
			codes <- resp.StatusCode
		}()
	}
	close(start)
	wg.Wait()
	close(codes)

	count := map[int]int{}
	for c := range codes {
		count[c]++
	}
	fmt.Println("sonuc (status -> adet):", count)
	if count[201] != 1 {
		fmt.Printf("HATA: %d basarili rezervasyon! (1 olmaliydi)\n", count[201])
		os.Exit(1)
	}
	fmt.Println("OK: koltuk tam 1 kez satildi")
}

func randomKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
