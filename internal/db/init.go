package db

import (
	"log"
	"os"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

func Init() {
	nodeID := os.Getenv("NODE_ID")
	if nodeID == "" {
		nodeID = "main"
	}
	dbName := APIDatabasePath(os.Getenv("HORIZON_API_DB"), nodeID)
	if _, err := os.Stat(dbName); err != nil {
		log.Fatalf("API database is missing at %q; refusing to create a parallel empty database: %v", dbName, err)
	}

	var err error
	DB, err = gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		log.Fatalf("DB Init Failed: %v", err)
	}
	if err = DB.AutoMigrate(&Block{}, &Transaction{}, &Agent{}, &License{}, &SystemLaw{}, &GlobalBank{}, &GlobalIndustry{}); err != nil {
		log.Fatalf("Migration Failed: %v", err)
	}
	if err = DB.FirstOrCreate(&SystemLaw{LawID: "LAW-001", Title: "Zero-Storage Private Key", Status: "MANDATORY"}).Error; err != nil {
		log.Fatalf("SystemLaw initialization failed: %v", err)
	}
	SeedGlobalEntities()
	log.Printf("API database initialized: %s", dbName)
}
