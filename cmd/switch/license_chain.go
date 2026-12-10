package main

import (
	"crypto/ecdsa"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"gorm.io/gorm"
)

// ═══════════════════════════════════════════════════════════════════
// Horizon Unified Chain — License Registry on Blockchain
//
// Every action (user, license, branch, tx batch) is a transaction
// in a single chain, signed by the owner private key.
// Switch verifies all against this chain.
// ═══════════════════════════════════════════════════════════════════

// ─── Tx Types ───
const (
	TxUserRegister     = "user.register"
	TxLicenseIssue     = "license.issue"
	TxLicenseRenew     = "license.renew"
	TxLicenseRevoke    = "license.revoke"
	TxBranchRegister   = "branch.register"
	TxBatch            = "tx.batch"
	TxKeyRotate        = "key.rotate"
	TxAudit            = "audit.event"
	TxIndustrialAnchor = "industrial.anchor"
)

// ─── Chain Block ───
type ChainBlock struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	BlockNum   int64     `gorm:"uniqueIndex;not null" json:"block_num"`
	PrevHash   string    `gorm:"not null" json:"prev_hash"`
	MerkleRoot string    `json:"merkle_root"`
	TxCount    int       `json:"tx_count"`
	Timestamp  int64     `json:"timestamp"`
	Hash       string    `gorm:"not null;index" json:"hash"`
	Signature  string    `json:"signature"`
	SignerAddr string    `json:"signer_addr"`
	CreatedAt  time.Time `json:"created_at"`
}

// ─── Tx in a block ───
type ChainTx struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TxID      string    `gorm:"uniqueIndex;not null" json:"tx_id"`
	BlockNum  int64     `gorm:"index;not null" json:"block_num"`
	TxType    string    `gorm:"index;not null" json:"tx_type"`
	Payload   string    `gorm:"type:text;not null" json:"payload"` // JSON
	TxHash    string    `gorm:"not null;index" json:"tx_hash"`
	Signature string    `json:"signature"`
	Timestamp int64     `json:"timestamp"`
	CreatedAt time.Time `json:"created_at"`
}

// ─── Chain state ───
var (
	chainMutex    sync.Mutex
	chainLoaded   bool
	chainOwnerPub string // hex public key of owner
)

// ─── Canonical tx message for signing ───
func canonicalTxMessage(txType, txID, payload string, ts int64) string {
	return fmt.Sprintf("HZTX1|%s|%s|%s|%d", txType, txID, payload, ts)
}

// ─── Canonical block message ───
func canonicalBlockMessage(blockNum int64, prevHash, merkleRoot string, ts int64) string {
	return fmt.Sprintf("HZBLK1|%d|%s|%s|%d", blockNum, prevHash, merkleRoot, ts)
}

// ─── Migrate chain tables ───
const licenseChainSchemaMigrationEnv = "HORIZON_ALLOW_LICENSE_CHAIN_SCHEMA_MIGRATION"
const licenseChainGenesisBootstrapEnv = "HORIZON_ALLOW_LICENSE_CHAIN_GENESIS_BOOTSTRAP"

func licenseChainSchemaMigrationAllowed() bool {
	return os.Getenv(licenseChainSchemaMigrationEnv) == "true"
}

func licenseChainGenesisBootstrapAllowed() bool {

	// Runtime Genesis bootstrap is permanently disabled. The legacy environment
	// variable is intentionally ignored; only an offline, verified import may
	// establish the locked v1.4 Genesis.
	return false

}

func migrateChain(db *gorm.DB) error {
	if !licenseChainSchemaMigrationAllowed() {
		if !db.Migrator().HasTable(&ChainBlock{}) || !db.Migrator().HasTable(&ChainTx{}) {
			return fmt.Errorf("license-chain schema is incomplete; automatic migration is disabled; set %s=true only for an intentional migration", licenseChainSchemaMigrationEnv)
		}
		return nil
	}
	return db.AutoMigrate(&ChainBlock{}, &ChainTx{})
}

// ─── Compute tx hash ───
func computeTxHash(txType, payload string, ts int64) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("HZTXH1|%s|%s|%d", txType, payload, ts)))
	return hex.EncodeToString(h[:])
}

// ─── Compute merkle root of txs ───
func computeBlockMerkleRoot(txHashes []string) string {
	if len(txHashes) == 0 {
		return ""
	}
	// simple two-level: hash of concatenated hashes (deterministic)
	h := sha256.New()
	for _, th := range txHashes {
		h.Write([]byte(th))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ─── Compute block hash ───
func computeBlockHash(blockNum int64, prevHash, merkleRoot string, ts int64) string {
	h := sha256.Sum256([]byte(canonicalBlockMessage(blockNum, prevHash, merkleRoot, ts)))
	return hex.EncodeToString(h[:])
}

// ═══════════════════════════════════════════════════════════════════
// GENESIS
// ═══════════════════════════════════════════════════════════════════

func createGenesisBlock(db *gorm.DB, ownerKey *ecdsa.PrivateKey) (*ChainBlock, error) {

	return nil, fmt.Errorf("runtime license-chain Genesis creation is permanently disabled; use a separately audited import of the locked v1.4 Genesis artifact")

}

// ═══════════════════════════════════════════════════════════════════
// ADD BLOCK (with txs)
// ═══════════════════════════════════════════════════════════════════

func addChainBlock(db *gorm.DB, ownerKey *ecdsa.PrivateKey, txs []ChainTx) (*ChainBlock, error) {
	chainMutex.Lock()
	if err := validateLicenseChainForWrite(db); err != nil {
		chainMutex.Unlock()
		return nil, err
	}
	defer chainMutex.Unlock()

	// get last block (cached)
	var last ChainBlock
	if err := db.Order("block_num DESC").First(&last).Error; err != nil {
		return nil, fmt.Errorf("no chain: %w", err)
	}

	// compute tx hashes + sign each tx
	txHashes := make([]string, 0, len(txs))
	for i := range txs {
		txHashes = append(txHashes, txs[i].TxHash)
	}
	merkle := computeBlockMerkleRoot(txHashes)

	blockNum := last.BlockNum + 1
	ts := time.Now().Unix()
	blockHash := computeBlockHash(blockNum, last.Hash, merkle, ts)
	sig, err := signData(ownerKey, []byte(canonicalBlockMessage(blockNum, last.Hash, merkle, ts)))
	if err != nil {
		return nil, err
	}
	addr := publicAddressFromKey(ownerKey)

	block := &ChainBlock{
		BlockNum:   blockNum,
		PrevHash:   last.Hash,
		MerkleRoot: merkle,
		TxCount:    len(txs),
		Timestamp:  ts,
		Hash:       blockHash,
		Signature:  sig,
		SignerAddr: addr,
	}
	if err := db.Create(block).Error; err != nil {
		return nil, err
	}

	// attach block_num and insert txs
	// BULK insert (100x faster)
	for i := range txs {
		txs[i].BlockNum = blockNum
	}
	if len(txs) > 0 {
		if err := db.CreateInBatches(txs, 1000).Error; err != nil {
			return nil, err
		}
	}

	log.Printf("⛓  Block #%d added (%d txs, merkle=%s)", blockNum, len(txs), merkle[:12])
	return block, nil
}

// ═══════════════════════════════════════════════════════════════════
// APPEND A SINGLE TX (creates a block with 1 tx)
// ═══════════════════════════════════════════════════════════════════

func canonicalTransactionFromPayload(txType string, payloadObj interface{}, timestamp int64) (Transaction, error) {
	var row Transaction
	payloadBytes, err := json.Marshal(payloadObj)
	if err != nil { return row, err }
	var fields struct {
		TxID string `json:"tx_id"`
		From string `json:"from"`
		To string `json:"to"`
		UserID string `json:"user_id"`
		Amount float64 `json:"amount"`
		LicenseID string `json:"license_id"`
		Type string `json:"type"`
		Payload string `json:"payload"`
		Timestamp int64 `json:"timestamp"`
	}
	if err := json.Unmarshal(payloadBytes, &fields); err != nil { return row, err }
	if timestamp <= 0 { timestamp = time.Now().Unix() }
	if timestamp > 1000000000000 { timestamp /= 1000000000 }
	if fields.Timestamp > 0 { timestamp = fields.Timestamp }
	txID := fields.TxID
	if txID == "" { txID = fmt.Sprintf("evt_%d_%s", time.Now().UnixNano(), randomHex(6)) }
	from := fields.From
	if from == "" { from = "system" }
	to := fields.To
	if to == "" { to = fields.UserID }
	txTypeValue := txType
	if fields.TxID != "" && fields.Type != "" { txTypeValue = fields.Type }
	payloadText := string(payloadBytes)
	if fields.TxID != "" && fields.Payload != "" { payloadText = fields.Payload }
	row = Transaction{
		TxID: txID, From: from, To: to, Amount: fields.Amount, Type: txTypeValue,
		Timestamp: timestamp, BlockIndex: -1, LicenseID: fields.LicenseID,
		Payload: payloadText, Synced: false,
	}
	return row, nil
}

// appendChainTx remains as a compatibility adapter. It queues into the canonical
// transactions table and never writes an independent chain block.
func appendChainTx(db *gorm.DB, ownerKey *ecdsa.PrivateKey, txType string, payloadObj interface{}) (*ChainTx, *ChainBlock, error) {
	if db == nil { return nil, nil, fmt.Errorf("canonical transaction database is nil") }
	if ownerKey == nil { return nil, nil, fmt.Errorf("USB authority key is locked") }
	row, err := canonicalTransactionFromPayload(txType, payloadObj, time.Now().Unix())
	if err != nil { return nil, nil, err }
	if err := db.Create(&row).Error; err != nil { return nil, nil, err }
	queued := &ChainTx{
		TxID: row.TxID, TxType: txType, Payload: row.Payload,
		TxHash: computeTxHash(txType, row.Payload, row.Timestamp), Timestamp: row.Timestamp,
	}
	return queued, nil, nil
}

// ═══════════════════════════════════════════════════════════════════
// VERIFY CHAIN
// ═══════════════════════════════════════════════════════════════════

func verifyChain(db *gorm.DB, ownerPub *ecdsa.PublicKey) (bool, error) {
	var blocks []ChainBlock
	if err := db.Order("block_num ASC").Find(&blocks).Error; err != nil {
		return false, err
	}
	if len(blocks) == 0 {
		return false, fmt.Errorf("empty chain")
	}

	var prev ChainBlock
	for i, b := range blocks {
		// check block num
		if b.BlockNum != int64(i) {
			return false, fmt.Errorf("block %d: wrong num %d", i, b.BlockNum)
		}
		// check prev hash
		if i > 0 && b.PrevHash != prev.Hash {
			return false, fmt.Errorf("block %d: prev hash mismatch", i)
		}
		// verify signature
		msg := canonicalBlockMessage(b.BlockNum, b.PrevHash, b.MerkleRoot, b.Timestamp)
		ok, err := verifySignature(ownerPub, []byte(msg), b.Signature)
		if err != nil || !ok {
			return false, fmt.Errorf("block %d: signature invalid", i)
		}
		prev = b
	}
	return true, nil
}

// ═══════════════════════════════════════════════════════════════════
// FIND LICENSE STATE FROM CHAIN
// ═══════════════════════════════════════════════════════════════════

type LicenseState struct {
	LicenseID  string `json:"license_id"`
	UserID     string `json:"user_id"`
	ProductID  string `json:"product_id"`
	Volume     int    `json:"volume"`
	Duration   int    `json:"duration"`
	IssuedAt   int64  `json:"issued_at"`
	ExpiresAt  int64  `json:"expires_at"`
	HardwareID string `json:"hardware_id"`
	Status     string `json:"status"` // active | revoked | expired
	IssuedIn   int64  `json:"issued_in_block"`
	UpdatedIn  int64  `json:"updated_in_block"`
}

func findLicenseState(db *gorm.DB, licenseID string) (*LicenseState, error) {
	var txs []ChainTx
	if err := db.
		Where("tx_type IN ?", []string{TxLicenseIssue, TxLicenseRenew, TxLicenseRevoke}).
		Order("block_num ASC").
		Find(&txs).Error; err != nil {
		return nil, err
	}
	var st *LicenseState
	for _, tx := range txs {
		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(tx.Payload), &payload); err != nil {
			continue
		}
		lid, _ := payload["license_id"].(string)
		if lid != licenseID {
			continue
		}
		switch tx.TxType {
		case TxLicenseIssue, TxLicenseRenew:
			st = &LicenseState{
				LicenseID:  lid,
				UserID:     strVal(payload, "user_id"),
				ProductID:  strVal(payload, "product_id"),
				Volume:     intVal(payload, "volume"),
				Duration:   intVal(payload, "duration"),
				IssuedAt:   int64Val(payload, "issued_at"),
				ExpiresAt:  int64Val(payload, "expires_at"),
				HardwareID: strVal(payload, "hardware_id"),
				Status:     "active",
				IssuedIn:   tx.BlockNum,
				UpdatedIn:  tx.BlockNum,
			}
		case TxLicenseRevoke:
			if st != nil {
				st.Status = "revoked"
				st.UpdatedIn = tx.BlockNum
			}
		}
	}
	if st == nil {
		return nil, fmt.Errorf("license not found in chain")
	}
	// check expiry
	if st.Status == "active" && time.Now().Unix() > st.ExpiresAt {
		st.Status = "expired"
	}
	return st, nil
}

// ─── helpers ───
func strVal(m map[string]interface{}, k string) string {
	v, _ := m[k].(string)
	return v
}
func intVal(m map[string]interface{}, k string) int {
	v, _ := m[k].(float64)
	return int(v)
}
func int64Val(m map[string]interface{}, k string) int64 {
	v, _ := m[k].(float64)
	return int64(v)
}

// ═══════════════════════════════════════════════════════════════════
// INIT
// ═══════════════════════════════════════════════════════════════════

func initLicenseChain(db *gorm.DB) error {

	if err := migrateChain(db); err != nil {
		return err
	}
	var count int64
	if err := db.Model(&ChainBlock{}).Count(&count).Error; err != nil {
		return fmt.Errorf("license-chain startup count: %w", err)
	}
	if count == 0 {
		return fmt.Errorf("license chain is empty; dynamic Genesis creation is disabled")
	}
	chainLoaded = true
	return nil

}

// EnsureGenesis — called from key unlock
func ensureChainGenesis(db *gorm.DB, ownerKey *ecdsa.PrivateKey) error {

	if db == nil {
		return fmt.Errorf("license-chain Genesis check: nil database")
	}
	var count int64
	if err := db.Model(&ChainBlock{}).Count(&count).Error; err != nil {
		return fmt.Errorf("license-chain Genesis check: %w", err)
	}
	if count == 0 {
		return fmt.Errorf("license chain is empty; dynamic Genesis creation is disabled")
	}
	return nil

}

// ─── helper: random hex string ───
func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		return fmt.Sprintf("%016x", time.Now().UnixNano())[:n*2]
	}
	return hex.EncodeToString(b)
}

// ─── P-OPT: cached last block for performance ───
var (
	lastBlockCache     *ChainBlock
	lastBlockCacheLock sync.RWMutex
)

func getLastBlockCached(db *gorm.DB) (*ChainBlock, error) {
	lastBlockCacheLock.RLock()
	if lastBlockCache != nil {
		defer lastBlockCacheLock.RUnlock()
		return lastBlockCache, nil
	}
	lastBlockCacheLock.RUnlock()

	lastBlockCacheLock.Lock()
	defer lastBlockCacheLock.Unlock()
	// double-check
	if lastBlockCache != nil {
		return lastBlockCache, nil
	}
	var last ChainBlock
	if err := db.Order("block_num DESC").First(&last).Error; err != nil {
		return nil, err
	}
	lastBlockCache = &last
	return &last, nil
}

func setLastBlockCache(b *ChainBlock) {
	lastBlockCacheLock.Lock()
	lastBlockCache = b
	lastBlockCacheLock.Unlock()
}
