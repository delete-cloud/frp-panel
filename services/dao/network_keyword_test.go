package dao

import (
	"context"
	"testing"

	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
	sqlite "github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type testDBManager struct {
	db *gorm.DB
}

func (m testDBManager) GetDB(string, string) *gorm.DB  { return m.db }
func (m testDBManager) GetDefaultDB() *gorm.DB         { return m.db }
func (m testDBManager) SetDB(string, string, *gorm.DB) {}
func (m testDBManager) RemoveDB(string, string)        {}
func (m testDBManager) SetDebug(bool)                  {}
func (m testDBManager) Init()                          {}

func newTestNetworkQuery(t *testing.T) NetworkQuery {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.Network{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Network{NetworkEntity: &models.NetworkEntity{
		UserId:   1,
		TenantId: 0,
		Name:     "backup-wg",
		CIDR:     "10.99.78.0/24",
	}}).Error; err != nil {
		t.Fatal(err)
	}

	application := app.NewApp()
	application.SetDBManager(testDBManager{db: db})
	return NewQuery(app.NewContext(context.Background(), application))
}

func TestListNetworksWithKeywordMatchesCIDR(t *testing.T) {
	query := newTestNetworkQuery(t)
	userInfo := &models.UserEntity{UserID: 1, TenantID: 0}

	networks, err := query.ListNetworksWithKeyword(userInfo, 1, 10, "10.99.78")
	if err != nil {
		t.Fatal(err)
	}
	if len(networks) != 1 || networks[0].Name != "backup-wg" {
		t.Fatalf("unexpected CIDR keyword result: %#v", networks)
	}
}

func TestCountNetworksWithKeywordMatchesCIDR(t *testing.T) {
	query := newTestNetworkQuery(t)
	userInfo := &models.UserEntity{UserID: 1, TenantID: 0}

	count, err := query.CountNetworksWithKeyword(userInfo, "10.99.78")
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("unexpected CIDR keyword count: %d", count)
	}
}
