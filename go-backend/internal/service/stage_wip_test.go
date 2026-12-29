package service

import (
	"os"
	"testing"

	"github.com/nilesh/pos-backend/internal/models"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Runs against a scratch MariaDB schema (PPP_TEST_DSN); skipped when not set.
func TestStageWipAvailable(t *testing.T) {
	dsn := os.Getenv("PPP_TEST_DSN")
	if dsn == "" {
		t.Skip("PPP_TEST_DSN not set")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.Exec("DROP TABLE IF EXISTS production_entries")
	if err := db.Exec(`CREATE TABLE production_entries (
		id BIGINT AUTO_INCREMENT PRIMARY KEY, production_order_id BIGINT NULL, pipe_config_id BIGINT NULL,
		stage_type VARCHAR(40), pipes_processed INT DEFAULT 0, pipes_completed INT DEFAULT 0, pipes_rejected INT DEFAULT 0,
		entry_date DATE NULL, created_at DATETIME NULL, updated_at DATETIME NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	s := &ProductionEntryService{db: db}
	add := func(cfg int, stage models.ProdStageType, processed, completed int) {
		db.Exec("INSERT INTO production_entries (pipe_config_id, stage_type, pipes_processed, pipes_completed) VALUES (?,?,?,?)", cfg, string(stage), processed, completed)
	}
	check := func(name string, cfg int, stage models.ProdStageType, want int) {
		got, _, err := s.GetStageWipForConfig(cfg, stage)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != want {
			t.Errorf("%s: available=%d want %d", name, got, want)
		}
	}

	// Pipe type 1: full double-wrap chain
	add(1, models.StageCuring1, 10, 10)
	check("Winding2 with 10 in Curing1", 1, models.StageWinding2, 10)
	add(1, models.StageWinding2, 6, 6)
	check("Winding2 after taking 6", 1, models.StageWinding2, 4)
	check("Coating2 with 6 finished Winding2", 1, models.StageCoating2, 6)
	add(1, models.StageCoating2, 5, 5)
	check("Coating2 after taking 5", 1, models.StageCoating2, 1)
	check("Curing2 fed by Coating2 only (5)", 1, models.StageCuring2, 5)

	// Curing 2 is fed by Coating AND Coating 2 together
	add(1, models.StageCoating, 3, 3)
	check("Curing2 fed by Coating(3)+Coating2(5)", 1, models.StageCuring2, 8)
	add(1, models.StageCuring2, 8, 8)
	check("Curing2 fully used", 1, models.StageCuring2, 0)
	check("FinalTesting after Curing2 done 8", 1, models.StageFinalTesting, 8)
	add(1, models.StageFinalTesting, 8, 8)
	check("FinalTesting fully used", 1, models.StageFinalTesting, 0)

	// Nothing waiting, never negative
	check("Winding2 for pipe type with no history", 2, models.StageWinding2, 0)
	check("Coating2 for pipe type with no history", 2, models.StageCoating2, 0)
	add(3, models.StageFinalTesting, 50, 0)
	check("never negative", 3, models.StageFinalTesting, 0)

	// Documented gap check: Winding and Winding2 both read Curing1
	add(4, models.StageCuring1, 10, 10)
	add(4, models.StageWinding, 10, 10)
	check("Winding2 still sees Curing1 pipes already taken by Winding (shared source)", 4, models.StageWinding2, 10)
}
