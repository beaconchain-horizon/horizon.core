package main

import (
	"log"
	"runtime"
	"sync"
	"time"

	"gorm.io/gorm"
)

type PendingTx struct {
	TxType    string
	Payload   interface{}
	Timestamp int64
}

type ChainBatcher struct {
	mu    sync.Mutex
	queue []PendingTx
	cfg   BatcherConfig
	db    *gorm.DB
	done  chan struct{}

	totalSubmitted int64
	totalFlushed   int64
	totalBlocks    int64
}

type BatcherConfig struct {
	MaxSize       int
	FlushInterval time.Duration
	SignWorkers   int
}

var (
	globalBatcher *ChainBatcher
	batcherMu     sync.RWMutex
)

func InitBatcher(db *gorm.DB, cfg BatcherConfig) {
	if cfg.MaxSize <= 0 {
		cfg.MaxSize = 50000
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = 50 * time.Millisecond
	}
	if cfg.SignWorkers <= 0 {
		cfg.SignWorkers = runtime.NumCPU()
	}
	b := &ChainBatcher{
		cfg:  cfg,
		db:   db,
		done: make(chan struct{}),
	}
	batcherMu.Lock()
	globalBatcher = b
	batcherMu.Unlock()
	go b.loop()
	log.Printf("⛓  batcher loop started, interval=%s", cfg.FlushInterval)
	log.Printf("⛓  batcher: max=%d interval=%s workers=%d",
		cfg.MaxSize, cfg.FlushInterval, cfg.SignWorkers)
}

func GetBatcher() *ChainBatcher {
	batcherMu.RLock()
	defer batcherMu.RUnlock()
	return globalBatcher
}

func (b *ChainBatcher) loop() {
	ticker := time.NewTicker(b.cfg.FlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-b.done:
			b.Flush()
			return
		case <-ticker.C:
			b.Flush()
		}
	}
}

func (b *ChainBatcher) Submit(txType string, payload interface{}) string {
	b.mu.Lock()
	b.queue = append(b.queue, PendingTx{
		TxType:    txType,
		Payload:   payload,
		Timestamp: time.Now().UnixNano(),
	})
	b.totalSubmitted++
	n := len(b.queue)
	full := n >= b.cfg.MaxSize
	b.mu.Unlock()

	if full {
		go b.Flush()
	}
	return "queued"
}

func (b *ChainBatcher) SubmitBatch(txType string, payloads []interface{}) {
	b.mu.Lock()
	for _, payload := range payloads {
		b.queue = append(b.queue, PendingTx{
			TxType:    txType,
			Payload:   payload,
			Timestamp: time.Now().UnixNano(),
		})
	}
	b.totalSubmitted += int64(len(payloads))
	n := len(b.queue)
	full := n >= b.cfg.MaxSize
	b.mu.Unlock()

	if full {
		go b.Flush()
	}
}

func (b *ChainBatcher) Flush() {
	if b == nil || b.db == nil { return }
	stateMutex.RLock()
	usbUnlocked := unlockedKey != nil
	stateMutex.RUnlock()
	if !usbUnlocked { return }
	b.mu.Lock()
	if len(b.queue) == 0 {
		b.mu.Unlock()
		return
	}
	pending := b.queue
	b.queue = nil
	b.mu.Unlock()
	rows := make([]Transaction, 0, len(pending))
	for _, item := range pending {
		row, err := canonicalTransactionFromPayload(item.TxType, item.Payload, item.Timestamp)
		if err != nil {
			log.Printf("canonical batch conversion failed: %v", err)
			b.mu.Lock()
			b.queue = append(pending, b.queue...)
			b.mu.Unlock()
			return
		}
		rows = append(rows, row)
	}
	if err := b.db.Transaction(func(txDB *gorm.DB) error {
		return txDB.CreateInBatches(&rows, 1000).Error
	}); err != nil {
		log.Printf("canonical batch enqueue failed: %v", err)
		b.mu.Lock()
		b.queue = append(pending, b.queue...)
		b.mu.Unlock()
		return
	}
	b.mu.Lock()
	b.totalFlushed += int64(len(rows))
	b.mu.Unlock()
	log.Printf("canonical batcher: %d transactions queued for consensus", len(rows))
}

func (b *ChainBatcher) Stats() map[string]int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return map[string]int64{
		"queued":          int64(len(b.queue)),
		"total_submitted": b.totalSubmitted,
		"total_flushed":   b.totalFlushed,
		"total_blocks":    b.totalBlocks,
		"max_size":        int64(b.cfg.MaxSize),
		"interval_ms":     b.cfg.FlushInterval.Milliseconds(),
		"workers":         int64(b.cfg.SignWorkers),
	}
}

func (b *ChainBatcher) Stop() {
	select {
	case <-b.done:
		return
	default:
		close(b.done)
	}
}
