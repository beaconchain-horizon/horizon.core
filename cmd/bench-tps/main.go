package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

var (
	TargetURL  = "http://127.0.0.1:8080"
	AdminToken = os.Getenv("ADMIN_TOKEN")
	LicenseID  = "TPS-BENCH-LIC"
	TxCount    = 10000
)

type Tx struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int    `json:"amount"`
}

type BatchPayload struct {
	SessionToken string `json:"session_token"`
	LicenseID    string `json:"license_id"`
	Txs          []Tx   `json:"txs"`
}

func main() {
	if AdminToken == "" {
		AdminToken = "tps-benchmark-admin-token-32chars-minimum"
	}

	fmt.Println("  → Requesting signing session...")
	sessPayload := []byte(`{"license_id":"` + LicenseID + `"}`)
	req, _ := http.NewRequest("POST", TargetURL+"/api/v1/signing/session", bytes.NewBuffer(sessPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Admin-Token", AdminToken)
	req.Header.Set("X-License-ID", LicenseID)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("  ❌ Failed to get session:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	var sessResp map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&sessResp)
	token, ok := sessResp["session_token"].(string)
	if !ok {
		fmt.Printf("  ❌ No session token. Server response: %v\n", sessResp)
		os.Exit(1)
	}
	fmt.Println("  ✅ Session token acquired")

	fmt.Printf("  → Generating %d transactions...\n", TxCount)
	txs := make([]Tx, TxCount)
	for i := 0; i < TxCount; i++ {
		txs[i] = Tx{
			From:   fmt.Sprintf("u%d", (i%50)+1),
			To:     fmt.Sprintf("u%d", ((i+5)%50)+1),
			Amount: 1,
		}
	}

	payload := BatchPayload{
		SessionToken: token,
		LicenseID:    LicenseID,
		Txs:          txs,
	}
	bodyBytes, _ := json.Marshal(payload)

	fmt.Printf("  → Sending batch of %d txs (Payload size: %.2f MB)...\n", TxCount, float64(len(bodyBytes))/1024/1024)

	req, _ = http.NewRequest("POST", TargetURL+"/api/v1/tx/batch", bytes.NewBuffer(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Admin-Token", AdminToken)
	req.Header.Set("X-License-ID", LicenseID)

	start := time.Now()
	resp, err = client.Do(req)
	if err != nil {
		fmt.Println("  ❌ Failed to send batch:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	duration := time.Since(start)

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)

	processed := 0.0
	if p, ok := result["processed"].(float64); ok {
		processed = p
	}

	fmt.Println("\n  ═══════════════════════════════════════════════════════════════")
	fmt.Printf("  📊 BENCHMARK RESULTS\n")
	fmt.Println("  ───────────────────────────────────────────────────────────────")
	fmt.Printf("  Batch Size:   %d transactions\n", TxCount)
	fmt.Printf("  Processed:    %.0f\n", processed)
	fmt.Printf("  Duration:     %d ms (%.3f seconds)\n", duration.Milliseconds(), duration.Seconds())
	
	if processed > 0 && duration.Seconds() > 0 {
		tps := processed / duration.Seconds()
		fmt.Printf("  ► TPS:        %.2f tx/sec\n", tps)
	} else {
		fmt.Printf("  ❌ Error:      %v\n", result["error"])
	}
	fmt.Println("  ═══════════════════════════════════════════════════════════════")
}
