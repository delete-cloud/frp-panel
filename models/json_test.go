package models

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/VaalaCat/frp-panel/pb"
	sqlite "github.com/glebarez/sqlite"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

func mustFinish(t *testing.T, fn func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		done <- fn()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("operation timed out")
	}
}

func testACL() *pb.AclConfig {
	return &pb.AclConfig{Acls: []*pb.AclRuleConfig{
		{
			Action: "allow",
			Src:    []string{"10.99.78.1", "10.99.78.3"},
			Dst:    []string{"10.99.78.2"},
		},
		{
			Action: "allow",
			Src:    []string{"10.99.78.2"},
			Dst:    []string{"10.99.78.1", "10.99.78.3"},
		},
	}}
}

func TestJSONScanAcceptsSQLiteString(t *testing.T) {
	var scanned JSON[*pb.AclConfig]
	if err := scanned.Scan(`{"Data":{"acls":[{"action":"allow","src":["10.99.78.1"],"dst":["10.99.78.2"]}]}}`); err != nil {
		t.Fatal(err)
	}
	if len(scanned.Data.GetAcls()) != 1 {
		t.Fatalf("unexpected ACL after string scan: %#v", scanned.Data)
	}
}

func TestJSONScanAcceptsBytes(t *testing.T) {
	var scanned JSON[*pb.AclConfig]
	if err := scanned.Scan([]byte(`{"Data":{"acls":[{"action":"allow","src":["10.99.78.1"],"dst":["10.99.78.2"]}]}}`)); err != nil {
		t.Fatal(err)
	}
	if len(scanned.Data.GetAcls()) != 1 {
		t.Fatalf("unexpected ACL after byte scan: %#v", scanned.Data)
	}
}

func TestGormArrayScanAcceptsSQLiteString(t *testing.T) {
	var scanned GormArray[string]
	if err := scanned.Scan(`["10.99.78.1","10.99.78.21"]`); err != nil {
		t.Fatal(err)
	}
	if len(scanned) != 2 || scanned[0] != "10.99.78.1" || scanned[1] != "10.99.78.21" {
		t.Fatalf("unexpected GormArray after string scan: %#v", scanned)
	}
}

func TestGormArrayValueRoundTripsTags(t *testing.T) {
	source := GormArray[string]{"10.99.78.1", "10.99.78.21"}
	value, err := source.Value()
	if err != nil {
		t.Fatal(err)
	}

	var scanned GormArray[string]
	if err := scanned.Scan(value); err != nil {
		t.Fatal(err)
	}
	if len(scanned) != len(source) || scanned[0] != source[0] || scanned[1] != source[1] {
		t.Fatalf("GormArray round trip mismatch: got %#v want %#v", scanned, source)
	}
}

func TestJSONValueRoundTripsACL(t *testing.T) {
	source := JSON[*pb.AclConfig]{Data: testACL()}
	value, err := source.Value()
	if err != nil {
		t.Fatal(err)
	}
	data, ok := value.([]byte)
	if !ok {
		t.Fatalf("expected []byte value, got %T", value)
	}

	var scanned JSON[*pb.AclConfig]
	if err := scanned.Scan(data); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(source.Data, scanned.Data) {
		t.Fatalf("ACL round trip mismatch: got %#v want %#v", scanned.Data, source.Data)
	}
}

func TestJSONValueRoundTripsSocket(t *testing.T) {
	name := "worker"
	address := "127.0.0.1:9000"
	source := JSON[*pb.Socket]{Data: &pb.Socket{Name: &name, Address: &address}}
	value, err := source.Value()
	if err != nil {
		t.Fatal(err)
	}

	var scanned JSON[*pb.Socket]
	if err := scanned.Scan(value); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(source.Data, scanned.Data) {
		t.Fatalf("socket round trip mismatch: got %#v want %#v", scanned.Data, source.Data)
	}
}

func TestNetworkACLBackupShapeDoesNotHang(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Network{}); err != nil {
		t.Fatal(err)
	}

	backupACL := `{"Data":{"acls":[{"action":"allow","src":["10.99.78.1","10.99.78.3"],"dst":["10.99.78.2"]},{"action":"allow","src":["10.99.78.2"],"dst":["10.99.78.1","10.99.78.3"]}]}}`
	if err := db.Exec(
		`insert into networks (id, name, user_id, tenant_id, c_id_r, acl) values (?, ?, ?, ?, ?, ?)`,
		2, "backup-wg", 1, 0, "10.99.78.0/24", backupACL,
	).Error; err != nil {
		t.Fatal(err)
	}

	var raw sql.NullString
	if err := db.Raw(`select acl from networks where id = ?`, 2).Scan(&raw).Error; err != nil {
		t.Fatal(err)
	}
	if !raw.Valid || raw.String != backupACL {
		t.Fatalf("unexpected raw ACL: %#v", raw)
	}

	var network Network
	mustFinish(t, func() error {
		return db.Where(&Network{
			Model: gorm.Model{ID: 2},
			NetworkEntity: &NetworkEntity{
				UserId:   1,
				TenantId: 0,
			},
		}).First(&network).Error
	})

	if network.ACL.Data == nil || len(network.ACL.Data.GetAcls()) != 2 {
		t.Fatalf("unexpected ACL after scan: %#v", network.ACL.Data)
	}

	pbNetwork := network.ToPB()
	mustFinish(t, func() error {
		_, err := json.Marshal(&pb.GetNetworkResponse{
			Status:  &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "success"},
			Network: pbNetwork,
		})
		return err
	})
}
