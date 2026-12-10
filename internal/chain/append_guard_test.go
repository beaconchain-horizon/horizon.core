package chain

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestAppendBlockFailsClosedWithoutWriting(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil { t.Fatal(err) }
	sqlDB, err := db.DB()
	if err != nil { t.Fatal(err) }
	defer sqlDB.Close()
	if err := db.AutoMigrate(&Block{}, &Transaction{}, &MerkleRoot{}); err != nil { t.Fatal(err) }
	if _, err := AppendBlock(db, []PendingTx{{TxID: "test-tx", TxType: "test", Payload: "{}"}}); err == nil {
		t.Fatal("direct append unexpectedly succeeded")
	}
	var count int64
	if err := db.Model(&Block{}).Count(&count).Error; err != nil { t.Fatal(err) }
	if count != 0 { t.Fatalf("direct append wrote %d blocks; want 0", count) }
}
