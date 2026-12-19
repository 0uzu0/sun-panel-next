package httpapi

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/0uzu0/sun-panel-next/backend/internal/database"
)

// TestMicroAppAdminDeleteCascades covers admin package deletion: it must remove
// every user's installation (including rows left over from deleted accounts
// the admin cannot see), the widget cards referencing the package and the
// packages' platform data, then the package itself.
func TestMicroAppAdminDeleteCascades(t *testing.T) {
	env := newMicroAppTestEnv(t)
	micro := &MicroAppHandler{DB: env.db, StorageDir: env.dir}
	env.engine.DELETE("/api/v1/admin/micro-apps/:id", micro.Delete)

	pkgID := env.uploadPackage(t, map[string]any{"key": "doomed-app"})
	for _, uid := range []uint{1, 2} {
		if err := env.db.Create(&database.MicroAppInstallation{UserID: uid, PackageID: pkgID, Enabled: true}).Error; err != nil {
			t.Fatal(err)
		}
	}
	// User 2's account no longer exists, but its installation row still does —
	// this is exactly the row that deadlocked deletion before the cascade.
	if err := env.db.Create(&database.MicroAppData{UserID: 2, PackageID: pkgID, Key: "items", Value: "[]"}).Error; err != nil {
		t.Fatal(err)
	}
	group := database.DashboardGroup{DashboardID: 1, UserID: 1, Title: "g"}
	if err := env.db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	card := database.DashboardCard{GroupID: group.ID, UserID: 1, Title: "w", Kind: "micro_app", MicroAppID: pkgID}
	if err := env.db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}

	recorder := env.do(t, http.MethodDelete, "/api/v1/admin/micro-apps/"+strconv.FormatUint(uint64(pkgID), 10), "", 1)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d (body %s)", recorder.Code, recorder.Body.String())
	}
	var count int64
	if err := env.db.Model(&database.MicroAppPackage{}).Where("id = ?", pkgID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("package rows = %d err=%v", count, err)
	}
	if err := env.db.Model(&database.MicroAppInstallation{}).Where("package_id = ?", pkgID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("installation rows = %d err=%v", count, err)
	}
	if err := env.db.Model(&database.MicroAppData{}).Where("package_id = ?", pkgID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("data rows = %d err=%v", count, err)
	}
	if err := env.db.Model(&database.DashboardCard{}).Where("kind = ? AND micro_app_id = ?", "micro_app", pkgID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("widget cards = %d err=%v", count, err)
	}
}
