package repository

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"woopen/internal/model"
)

func TestSettingsCacheAndAdminPasswordPersistence(t *testing.T) {
	db, err := NewDatabase(filepath.Join(t.TempDir(), "settings.db"))
	if err != nil {
		t.Fatalf("NewDatabase failed: %v", err)
	}
	defer db.Close()

	repo := NewSettingsRepository(db.DB())
	s1, err := repo.Get()
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if s1.TokenVersion != 1 || s1.AdminPasswordHash != "" {
		t.Fatalf("unexpected defaults: version=%d hash=%q", s1.TokenVersion, s1.AdminPasswordHash)
	}

	// 修改返回对象不应污染进程内缓存
	s1.SiteTitle = "MUTATED"
	s2, err := repo.Get()
	if err != nil {
		t.Fatalf("second Get failed: %v", err)
	}
	if s2.SiteTitle == "MUTATED" {
		t.Fatal("SettingsRepository.Get() returned shared pointer instead of copy")
	}

	// 更新密码哈希并递增版本号
	newVer, err := repo.UpdateAdminPassword("$2a$10$dummyhashvalue")
	if err != nil {
		t.Fatalf("UpdateAdminPassword failed: %v", err)
	}
	if newVer != 2 {
		t.Fatalf("newVer = %d, want 2", newVer)
	}

	s3, err := repo.Get()
	if err != nil {
		t.Fatalf("Get after UpdateAdminPassword failed: %v", err)
	}
	if s3.TokenVersion != 2 || s3.AdminPasswordHash != "$2a$10$dummyhashvalue" {
		t.Fatalf("persisted values mismatch: %+v", s3)
	}
}

func TestTryConsumeDownloadAtomicAndRollback(t *testing.T) {
	db, err := NewDatabase(filepath.Join(t.TempDir(), "quota.db"))
	if err != nil {
		t.Fatalf("NewDatabase failed: %v", err)
	}
	defer db.Close()

	repo := NewShareRepository(db.DB())
	share := &model.Share{
		ShareCode:    "limit3",
		TargetType:   "file",
		TargetID:     "fid-1",
		TargetPath:   "/a.bin",
		TargetName:   "a.bin",
		IsActive:     true,
		MaxDownloads: 3,
	}
	if err := repo.Create(share); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	const workers = 20
	var succeeded atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ok, err := repo.TryConsumeDownload(share.ID)
			if err != nil {
				t.Errorf("TryConsumeDownload err: %v", err)
				return
			}
			if ok {
				succeeded.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := succeeded.Load(); got != 3 {
		t.Fatalf("concurrent atomic consume succeeded %d times, want exactly 3", got)
	}

	// 回滚不会低于 0
	for i := 0; i < 5; i++ {
		if err := repo.RollbackDownload(share.ID); err != nil {
			t.Fatalf("RollbackDownload err: %v", err)
		}
	}
	got, err := repo.GetByID(share.ID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if got.DownloadCount != 0 {
		t.Fatalf("DownloadCount after over-rollback = %d, want 0", got.DownloadCount)
	}
}

func TestAccessLogLocalStatsAndTrend(t *testing.T) {
	db, err := NewDatabase(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatalf("NewDatabase failed: %v", err)
	}
	defer db.Close()

	shareRepo := NewShareRepository(db.DB())
	share := &model.Share{
		ShareCode:  "stats1",
		TargetType: "file",
		TargetID:   "fid-s",
		TargetPath: "/s",
		TargetName: "s",
		IsActive:   true,
	}
	if err := shareRepo.Create(share); err != nil {
		t.Fatal(err)
	}

	logRepo := NewAccessLogRepository(db.DB())
	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	if err := logRepo.Create(&model.AccessLog{ShareID: share.ID, Action: "view", AccessedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := logRepo.Create(&model.AccessLog{ShareID: share.ID, Action: "download", AccessedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := logRepo.Create(&model.AccessLog{ShareID: share.ID, Action: "view", AccessedAt: yesterday}); err != nil {
		t.Fatal(err)
	}

	totalViews, totalDownloads, todayViews, err := logRepo.GetStats()
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}
	if totalViews != 2 || totalDownloads != 1 || todayViews != 1 {
		t.Fatalf("stats=(%d,%d,%d), want (2,1,1)", totalViews, totalDownloads, todayViews)
	}

	trend, err := logRepo.GetTrend()
	if err != nil {
		t.Fatalf("GetTrend failed: %v", err)
	}
	if len(trend) != 3 {
		t.Fatalf("trend entries = %d, want 3: %+v", len(trend), trend)
	}
}
