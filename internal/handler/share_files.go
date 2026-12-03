package handler

import (
	"context"
	"errors"
	"woopen/internal/model"
	"woopen/internal/wopan"
)

const (
	shareListPageStart = 1
	shareListPageSize  = 100
	maxSharePages      = 20
)

func (h *Handler) listAllShareFilesCtx(ctx context.Context, dirID string) ([]*model.FileInfo, error) {
	if dirID == "" {
		return nil, errors.New("缺少目录ID")
	}

	files := make([]*model.FileInfo, 0, shareListPageSize)
	for page := shareListPageStart; page < shareListPageStart+maxSharePages; page++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		req := ListRequest{
			DirID:    dirID,
			Page:     page,
			PageSize: shareListPageSize,
		}
		var pageFiles []*model.FileInfo
		if cached, ok := h.listCache.Get(req); ok {
			pageFiles = cached
		} else {
			if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
				return nil, errors.New("云盘客户端未初始化")
			}
			fetched, err := h.wopanClient.ListFilesCtx(ctx, wopan.ListFilesOptions{
				DirID:    dirID,
				Page:     page,
				PageSize: shareListPageSize,
			})
			if err != nil {
				return nil, err
			}
			h.listCache.Set(req, fetched)
			pageFiles = fetched
		}

		if len(pageFiles) == 0 {
			return files, nil
		}
		files = append(files, pageFiles...)
		if len(pageFiles) < shareListPageSize {
			break
		}
	}
	return files, nil
}
