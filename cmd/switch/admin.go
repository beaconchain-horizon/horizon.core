package main

import (
	"horizon-core/internal/crypto/wots/rfc8391"
	"horizon-core/internal/chain"
	"crypto/sha256"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// ============================================================
// ADMIN SESSION STORE (in-memory)
// ============================================================

var (
	adminSessions = make(map[string]time.Time)
	adminMutex    sync.RWMutex

	auditLog   []AuditEntry
	auditMutex sync.Mutex
)

type AuditEntry struct {
	ID        int64  `json:"id"`
	Timestamp int64  `json:"timestamp"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	Details   string `json:"details"`
	IP        string `json:"ip"`
}

func sessionTTL() int {
	s := os.Getenv("ADMIN_SESSION_TTL")
	if s == "" {
		return 3600
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return 3600
	}
	return v
}

func checkAdminPassword(input string) bool {
	envHash := os.Getenv("ADMIN_PASSWORD_HASH")
	if envHash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(envHash), []byte(input)) == nil
}

func createAdminSession() string {
	b := make([]byte, 32)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	adminMutex.Lock()
	adminSessions[tok] = time.Now().Add(time.Duration(sessionTTL()) * time.Second)
	adminMutex.Unlock()
	return tok
}

func validateAdminSession(tok string) bool {
	adminMutex.RLock()
	exp, ok := adminSessions[tok]
	adminMutex.RUnlock()
	return ok && time.Now().Before(exp)
}

func revokeAdminSession(tok string) {
	adminMutex.Lock()
	delete(adminSessions, tok)
	adminMutex.Unlock()
}

// ============================================================
// AUDIT
// ============================================================

func addAudit(action, target, details, ip string) {
	auditMutex.Lock()
	defer auditMutex.Unlock()
	auditLog = append(auditLog, AuditEntry{
		ID:        int64(len(auditLog) + 1),
		Timestamp: time.Now().Unix(),
		Action:    action,
		Target:    target,
		Details:   details,
		IP:        ip,
	})
	if len(auditLog) > 500 {
		auditLog = auditLog[len(auditLog)-500:]
	}
}

// ============================================================
// MIDDLEWARE
// ============================================================

func adminAuthRequired() gin.HandlerFunc {
	envToken := os.Getenv("ADMIN_TOKEN")
	return func(c *gin.Context) {
		tok := c.GetHeader("X-Admin-Token")
		if tok == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "no token"})
			return
		}

		// Check 1: env ADMIN_TOKEN (master token)
		isValid := false
		if envToken != "" && tok == envToken {
			isValid = true
		}
		// Check 2: session token (from adminLoginHandler)
		if !isValid && validateAdminSession(tok) {
			isValid = true
		}

		if !isValid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		stateMutex.RLock()
		key := unlockedKey
		stateMutex.RUnlock()
		if key == nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "key is locked — call /api/v1/key/unlock first"})
			return
		}
		c.Next()
	}
}

// ============================================================
// HANDLERS
// ============================================================

func adminLoginHandler(c *gin.Context) {
	var req struct {
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !checkAdminPassword(req.Password) {
		addAudit("login_fail", "-", "wrong password", c.ClientIP())
		c.JSON(http.StatusUnauthorized, gin.H{"error": "wrong password"})
		return
	}
	tok := createAdminSession()
	addAudit("login", "-", "admin logged in", c.ClientIP())
	c.JSON(http.StatusOK, gin.H{
		"status":     "ok",
		"token":      tok,
		"expires_in": sessionTTL(),
	})
}

func adminLogoutHandler(c *gin.Context) {
	tok := c.GetHeader("X-Admin-Token")
	revokeAdminSession(tok)
	addAudit("logout", "-", "admin logged out", c.ClientIP())
	c.JSON(http.StatusOK, gin.H{"status": "logged out"})
}

func listBanksHandler(c *gin.Context) {
	var banks []BankAccount
	db.Order("created_at desc").Find(&banks)

	type bankWithLicense struct {
		BankAccount
		Balance float64  `json:"balance"`
		License *License `json:"license,omitempty"`
	}

	out := make([]bankWithLicense, 0, len(banks))
	for _, b := range banks {
		var lic License
		var ptr *License
		if err := db.Where("user_id = ?", b.BankID).
			Order("created_at desc").
			First(&lic).Error; err == nil {
			ptr = &lic
		}

		var acc Account
		db.Where("bank_id = ?", b.BankID).First(&acc)

		out = append(out, bankWithLicense{
			BankAccount: b,
			Balance:     acc.Balance,
			License:     ptr,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"total": len(out),
		"banks": out,
	})
}

func adminAuditHandler(c *gin.Context) {
	auditMutex.Lock()
	defer auditMutex.Unlock()
	out := make([]AuditEntry, len(auditLog))
	for i, e := range auditLog {
		out[len(auditLog)-1-i] = e
	}
	c.JSON(http.StatusOK, gin.H{
		"total":   len(out),
		"entries": out,
	})
}

func adminIssueLicenseHandler(c *gin.Context) {
	var req struct {
		LicenseID string `json:"license_id" binding:"required"`
		UserID string `json:"user_id" binding:"required"`
		ProductID string `json:"product_id"`
		Volume int `json:"volume"`
		Duration int `json:"duration"`
		LicenseType string `json:"license_type"`
		MerkleRoot string `json:"merkle_root"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	stateMutex.RLock()
	key := unlockedKey
	stateMutex.RUnlock()
	if key == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "USB authority key is locked"})
		return
	}
	if req.ProductID == "" { req.ProductID = "horizon-core" }
	if req.Duration == 0 { req.Duration = 8760 }
	if req.Volume <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "license volume must be positive"})
		return
	}
	now := time.Now().Unix()
	lic := &License{
		LicenseID: req.LicenseID, UserID: req.UserID, ProductID: req.ProductID,
		Volume: req.Volume, Duration: req.Duration, MerkleRoot: req.MerkleRoot,
		IssuedAt: now, ExpiresAt: now + int64(req.Duration)*86400,
		Status: "pending", LicenseType: req.LicenseType,
	}
	if err := db.AutoMigrate(&chain.OTSState{}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "OTS state migration failed"})
		return
	}
	var otsState chain.OTSState
	var currentIndex uint32
	if err := db.Transaction(func(txDB *gorm.DB) error {
		if err := txDB.FirstOrCreate(&otsState, chain.OTSState{ID: 1}).Error; err != nil { return err }
		currentIndex = otsState.NextIndex
		otsState.NextIndex++
		return txDB.Save(&otsState).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "OTS state update failed"})
		return
	}
	addr := rfc8391.NewOTSAddress(0, 0, currentIndex)
	sk, pk, err := rfc8391.GenerateKeyPair(rand.Reader, addr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "WOTS+ key generation failed"})
		return
	}
	defer sk.Destroy()
	lic.WOTSPubKey = fmt.Sprintf("%s:%s:%d:%d:%d",
		hex.EncodeToString(pk.Bytes()), hex.EncodeToString(pk.PublicSeed()), 0, 0, currentIndex)
	if lic.MerkleRoot == "" { lic.MerkleRoot = licenseMerkleRoot(lic) }
	msg := licenseCanonicalMessage(lic)
	sig, err := signData(key, []byte(msg))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "ECDSA signing failed"})
		return
	}
	lic.Signature = sig
	msgHash := sha256.Sum256([]byte(msg))
	wotsSig, err := sk.SignOnce(msgHash[:])
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "WOTS+ signing failed"})
		return
	}
	lic.WOTSSignature = hex.EncodeToString(wotsSig)
	licensePayload, err := json.Marshal(lic)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "license serialization failed"})
		return
	}
	queueTx := &Transaction{
		TxID: fmt.Sprintf("lic_%s_%d", lic.LicenseID, time.Now().UnixNano()),
		From: "system", To: lic.UserID, Amount: 0, Type: TxLicenseIssue,
		Timestamp: time.Now().Unix(), BlockIndex: -1, LicenseID: lic.LicenseID,
		Payload: string(licensePayload), Synced: false,
	}
	if err := db.Transaction(func(txDB *gorm.DB) error {
		if err := txDB.Create(lic).Error; err != nil { return err }
		return txDB.Create(queueTx).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "license could not be queued"})
		return
	}
	addAudit("issue_license", lic.LicenseID, "queued for canonical block consensus", c.ClientIP())
	c.JSON(http.StatusAccepted, gin.H{"status": "pending_consensus", "license": lic, "transaction_id": queueTx.TxID})
}

func revokeLicenseHandler(c *gin.Context) {
	var req struct { LicenseID string `json:"license_id" binding:"required"` }
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	stateMutex.RLock()
	key := unlockedKey
	stateMutex.RUnlock()
	if key == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "USB authority key is locked"})
		return
	}
	var lic License
	if err := db.Where("license_id = ?", req.LicenseID).First(&lic).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "license not found"})
		return
	}
	if lic.Status != "active" {
		c.JSON(http.StatusConflict, gin.H{"error": "only an active license can be revoked"})
		return
	}
	payload, err := json.Marshal(map[string]string{"license_id": lic.LicenseID, "action": "revoke"})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "revoke transaction serialization failed"})
		return
	}
	queueTx := &Transaction{
		TxID: fmt.Sprintf("revoke_%s_%d", lic.LicenseID, time.Now().UnixNano()),
		From: "system", To: lic.UserID, Type: TxLicenseRevoke,
		Timestamp: time.Now().Unix(), BlockIndex: -1, LicenseID: lic.LicenseID,
		Payload: string(payload), Synced: false,
	}
	if err := db.Transaction(func(txDB *gorm.DB) error {
		result := txDB.Model(&License{}).
			Where("license_id = ? AND status = ?", lic.LicenseID, "active").
			Update("status", "revocation_pending")
		if result.Error != nil { return result.Error }
		if result.RowsAffected != 1 { return gorm.ErrRecordNotFound }
		return txDB.Create(queueTx).Error
	}); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "revocation could not be queued"})
		return
	}
	addAudit("revoke_license", lic.LicenseID, "revocation pending canonical consensus", c.ClientIP())
	c.JSON(http.StatusAccepted, gin.H{"status": "revocation_pending", "license_id": lic.LicenseID, "transaction_id": queueTx.TxID})
}
