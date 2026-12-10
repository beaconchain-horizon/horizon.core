package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
)

type VR struct {
	Role   string `json:"role"`
	Vote   string `json:"vote"`
	Reason string `json:"reason"`
}

type P struct {
	BlockNumber uint64            `json:"block_number"`
	BlockHash   string            `json:"block_hash"`
	PrevHash    string            `json:"prev_hash"`
	MerkleRoot  string            `json:"merkle_root"`
	Timestamp   int64             `json:"timestamp"`
	TxCount     int               `json:"tx_count"`
	Signature   string            `json:"signature"`
	SignerAddr  string            `json:"signer_addr"`
	Txs         []json.RawMessage `json:"txs"`
	Licenses    []json.RawMessage `json:"licenses"`
}

var (
	blocks int64
	txs    int64
	mu     sync.Mutex
)

func main() {
	port := os.Getenv("AGENT_NODE_PORT")
	if port == "" { port = "9008" }
	http.HandleFunc("/health", health)
	http.HandleFunc("/consensus", consensus)
	http.HandleFunc("/stats", statsHandler)
	if monitorRoot := os.Getenv("HORIZON_MONITOR_ROOT"); monitorRoot != "" { http.Handle("/", http.FileServer(http.Dir(monitorRoot))) }
	bind := os.Getenv("AGENT_NODE_BIND")
	if bind == "" { bind = "127.0.0.1" }
	addr := bind + ":" + port
	log.Printf("Agent Guardian on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"role": "AgentGuardian", "status": "online"})
}

func consensus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var p P
	body, _ := io.ReadAll(io.LimitReader(r.Body, 128<<20))
	if err := json.Unmarshal(body, &p); err != nil {
		json.NewEncoder(w).Encode(VR{Role: "AgentGuardian", Vote: "REJECT", Reason: "bad json"})
		return
	}
	mu.Lock()
	blocks++
	txs += int64(p.TxCount)
	b, t := blocks, txs
	mu.Unlock()
	if p.BlockNumber == 0 || len(p.BlockHash) != 64 || len(p.PrevHash) != 64 ||
		len(p.MerkleRoot) != 64 || p.Timestamp <= 0 || len(p.Signature) != 128 ||
		p.SignerAddr == "" || p.TxCount != len(p.Txs) {
		json.NewEncoder(w).Encode(VR{Role: "AgentGuardian", Vote: "REJECT", Reason: "incomplete or inconsistent block envelope"})
		return
	}
	if p.TxCount > 1000000 || len(p.Txs) == 0 {
		json.NewEncoder(w).Encode(VR{Role: "AgentGuardian", Vote: "REJECT", Reason: "abnormal block size"})
		return
	}
	json.NewEncoder(w).Encode(VR{Role: "AgentGuardian", Vote: "ACCEPT", Reason: fmt.Sprintf("independent envelope check ok blocks=%d txs=%d licenses=%d", b, t, len(p.Licenses))})
}

func statsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	mu.Lock()
	defer mu.Unlock()
	json.NewEncoder(w).Encode(map[string]interface{}{"role": "AgentGuardian", "blocks": blocks, "txs": txs})
}
