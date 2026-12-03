package repository

import (
	"database/sql"
	"sort"
	"time"
	"woopen/internal/model"
)

func clampRepoPagination(page, pageSize, defaultSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = defaultSize
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

// ShareRepository 分享仓库
type ShareRepository struct {
	db *sql.DB
}

// NewShareRepository 创建分享仓库
func NewShareRepository(db *sql.DB) *ShareRepository {
	return &ShareRepository{db: db}
}

// Create 创建分享
func (r *ShareRepository) Create(share *model.Share) error {
	result, err := r.db.Exec(`
		INSERT INTO shares (share_code, target_type, target_id, target_path, target_name, password, expire_at, description, is_active, max_downloads, is_direct)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		share.ShareCode,
		share.TargetType,
		share.TargetID,
		share.TargetPath,
		share.TargetName,
		share.Password,
		share.ExpireAt,
		share.Description,
		share.IsActive,
		share.MaxDownloads,
		share.IsDirect,
	)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	share.ID = id
	return nil
}

// GetByCode 通过code获取分享
func (r *ShareRepository) GetByCode(code string) (*model.Share, error) {
	var share model.Share
	var expireAt sql.NullTime
	var maxDownloads sql.NullInt64
	err := r.db.QueryRow(`
		SELECT id, share_code, target_type, target_id, target_path, target_name,
			   password, expire_at, description, created_at, is_active, view_count, download_count, max_downloads, is_direct
		FROM shares WHERE share_code = ?
	`, code).Scan(
		&share.ID,
		&share.ShareCode,
		&share.TargetType,
		&share.TargetID,
		&share.TargetPath,
		&share.TargetName,
		&share.Password,
		&expireAt,
		&share.Description,
		&share.CreatedAt,
		&share.IsActive,
		&share.ViewCount,
		&share.DownloadCount,
		&maxDownloads,
		&share.IsDirect,
	)
	if err != nil {
		return nil, err
	}
	if expireAt.Valid {
		share.ExpireAt = &expireAt.Time
	}
	if maxDownloads.Valid {
		share.MaxDownloads = maxDownloads.Int64
	}
	return &share, nil
}

// GetByID 通过ID获取分享
func (r *ShareRepository) GetByID(id int64) (*model.Share, error) {
	var share model.Share
	var expireAt sql.NullTime
	var maxDownloads sql.NullInt64
	err := r.db.QueryRow(`
		SELECT id, share_code, target_type, target_id, target_path, target_name,
			   password, expire_at, description, created_at, is_active, view_count, download_count, max_downloads, is_direct
		FROM shares WHERE id = ?
	`, id).Scan(
		&share.ID,
		&share.ShareCode,
		&share.TargetType,
		&share.TargetID,
		&share.TargetPath,
		&share.TargetName,
		&share.Password,
		&expireAt,
		&share.Description,
		&share.CreatedAt,
		&share.IsActive,
		&share.ViewCount,
		&share.DownloadCount,
		&maxDownloads,
		&share.IsDirect,
	)
	if err != nil {
		return nil, err
	}
	if expireAt.Valid {
		share.ExpireAt = &expireAt.Time
	}
	if maxDownloads.Valid {
		share.MaxDownloads = maxDownloads.Int64
	}
	return &share, nil
}

// List 获取分享列表
func (r *ShareRepository) List(page, pageSize int) ([]*model.Share, int64, error) {
	page, pageSize = clampRepoPagination(page, pageSize, 20)

	// 获取总数
	var total int64
	err := r.db.QueryRow(`SELECT COUNT(*) FROM shares`).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	// 获取分页数据
	offset := (page - 1) * pageSize
	rows, err := r.db.Query(`
		SELECT id, share_code, target_type, target_id, target_path, target_name,
			   password, expire_at, description, created_at, is_active, view_count, download_count, max_downloads, is_direct
		FROM shares ORDER BY created_at DESC LIMIT ? OFFSET ?
	`, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var shares []*model.Share
	for rows.Next() {
		var share model.Share
		var expireAt sql.NullTime
		var maxDownloads sql.NullInt64
		err := rows.Scan(
			&share.ID,
			&share.ShareCode,
			&share.TargetType,
			&share.TargetID,
			&share.TargetPath,
			&share.TargetName,
			&share.Password,
			&expireAt,
			&share.Description,
			&share.CreatedAt,
			&share.IsActive,
			&share.ViewCount,
			&share.DownloadCount,
			&maxDownloads,
			&share.IsDirect,
		)
		if err != nil {
			return nil, 0, err
		}
		if expireAt.Valid {
			share.ExpireAt = &expireAt.Time
		}
		if maxDownloads.Valid {
			share.MaxDownloads = maxDownloads.Int64
		}
		shares = append(shares, &share)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return shares, total, nil
}

// Update 更新分享
func (r *ShareRepository) Update(share *model.Share) error {
	_, err := r.db.Exec(`
		UPDATE shares SET
			share_code = ?,
			password = ?,
			expire_at = ?,
			description = ?,
			is_active = ?,
			max_downloads = ?,
			is_direct = ?
		WHERE id = ?
	`,
		share.ShareCode,
		share.Password,
		share.ExpireAt,
		share.Description,
		share.IsActive,
		share.MaxDownloads,
		share.IsDirect,
		share.ID,
	)
	return err
}

// Delete 删除分享
func (r *ShareRepository) Delete(id int64) error {
	_, err := r.db.Exec(`DELETE FROM shares WHERE id = ?`, id)
	return err
}

// IncrementViewCount 增加访问计数
func (r *ShareRepository) IncrementViewCount(id int64) error {
	_, err := r.db.Exec(`UPDATE shares SET view_count = view_count + 1 WHERE id = ?`, id)
	return err
}

// IncrementDownloadCount 增加下载计数
func (r *ShareRepository) IncrementDownloadCount(id int64) error {
	_, err := r.db.Exec(`UPDATE shares SET download_count = download_count + 1 WHERE id = ?`, id)
	return err
}

// TryConsumeDownload 原子扣减一次下载配额；若分享已禁用或已达上限则返回 false。
func (r *ShareRepository) TryConsumeDownload(id int64) (bool, error) {
	res, err := r.db.Exec(`
		UPDATE shares
		SET download_count = download_count + 1
		WHERE id = ? AND is_active = 1 AND (max_downloads = 0 OR download_count < max_downloads)
	`, id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

// RollbackDownload 在上游取链失败时回滚下载计数（不低于 0）。
func (r *ShareRepository) RollbackDownload(id int64) error {
	_, err := r.db.Exec(`
		UPDATE shares
		SET download_count = MAX(0, download_count - 1)
		WHERE id = ?
	`, id)
	return err
}

// CodeExists 检查share_code是否存在
func (r *ShareRepository) CodeExists(code string) (bool, error) {
	var count int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM shares WHERE share_code = ?`, code).Scan(&count)
	return count > 0, err
}

// AccessLogRepository 访问日志仓库
type AccessLogRepository struct {
	db *sql.DB
}

// NewAccessLogRepository 创建访问日志仓库
func NewAccessLogRepository(db *sql.DB) *AccessLogRepository {
	return &AccessLogRepository{db: db}
}

// Create 创建访问日志（显式写入本地时间戳，确保与范围查询及 idx_logs_time 对齐）
func (r *AccessLogRepository) Create(log *model.AccessLog) error {
	accessedAt := log.AccessedAt
	if accessedAt.IsZero() {
		accessedAt = time.Now()
	}
	_, err := r.db.Exec(`
		INSERT INTO access_logs (share_id, action, ip_address, user_agent, referer, accessed_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, log.ShareID, log.Action, log.IPAddress, log.UserAgent, log.Referer, accessedAt)
	return err
}

// GetStats 获取统计数据
func (r *AccessLogRepository) GetStats() (totalViews, totalDownloads, todayViews int64, err error) {
	err = r.db.QueryRow(`SELECT COUNT(*) FROM access_logs WHERE action = 'view'`).Scan(&totalViews)
	if err != nil {
		return
	}
	err = r.db.QueryRow(`SELECT COUNT(*) FROM access_logs WHERE action = 'download'`).Scan(&totalDownloads)
	if err != nil {
		return
	}
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	endOfDay := startOfDay.AddDate(0, 0, 1)
	err = r.db.QueryRow(`
		SELECT COUNT(*) FROM access_logs 
		WHERE action = 'view' AND accessed_at >= ? AND accessed_at < ?
	`, startOfDay, endOfDay).Scan(&todayViews)
	return
}

// GetTrend 获取最近7天趋势（按本地时间零点起止范围查询，命中 idx_logs_time 索引）
func (r *AccessLogRepository) GetTrend() ([]map[string]interface{}, error) {
	now := time.Now()
	loc := now.Location()
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	start := startOfToday.AddDate(0, 0, -6)
	end := startOfToday.AddDate(0, 0, 1)

	rows, err := r.db.Query(`
		SELECT accessed_at, action
		FROM access_logs 
		WHERE accessed_at >= ? AND accessed_at < ?
		ORDER BY accessed_at ASC
	`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type trendKey struct {
		date   string
		action string
	}
	counts := make(map[trendKey]int64)
	for rows.Next() {
		var accessedAt time.Time
		var action string
		if err := rows.Scan(&accessedAt, &action); err != nil {
			return nil, err
		}
		key := trendKey{
			date:   accessedAt.In(loc).Format("2006-01-02"),
			action: action,
		}
		counts[key]++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	keys := make([]trendKey, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].date != keys[j].date {
			return keys[i].date < keys[j].date
		}
		return keys[i].action < keys[j].action
	})

	result := make([]map[string]interface{}, 0, len(keys))
	for _, k := range keys {
		result = append(result, map[string]interface{}{
			"date":   k.date,
			"action": k.action,
			"count":  counts[k],
		})
	}
	return result, nil
}
