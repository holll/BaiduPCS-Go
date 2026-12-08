package baidupcs

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/qjfoidnh/BaiduPCS-Go/requester"
)

// ShareListItem 是百度分享列表中的一个条目；Path 用于继续访问源目录。
type ShareListItem struct {
	FsID        int64
	Path        string
	Filename    string
	Size        int64
	IsDir       bool
	MD5         string
	ServerMtime int64
}

// ShareListPage 是一页分享条目；More 为 nil 时服务端未提供明确的翻页标记。
type ShareListPage struct {
	Items []ShareListItem
	More  *bool
}

// GetShareListPage 读取一页 /share/list。调用方须已访问分享页并按需验证提取码。
func (pcs *BaiduPCS) GetShareListPage(listURL, referer string) (ShareListPage, string) {
	data, panErr := pcs.sendReqReturnReadCloser(reqTypePan, OperationShareFileSavetoLocal, http.MethodGet, listURL, nil, map[string]string{
		"User-Agent":   requester.UserAgent,
		"Content-Type": "application/x-www-form-urlencoded; charset=UTF-8",
		"Referer":      referer,
	})
	if panErr != nil {
		return ShareListPage{}, "提交分享项查询请求时发生错误"
	}
	defer data.Close()

	const maxPageBytes = 8 << 20
	body, err := io.ReadAll(io.LimitReader(data, maxPageBytes+1))
	if err != nil {
		return ShareListPage{}, "读取分享项查询响应失败"
	}
	if len(body) > maxPageBytes {
		return ShareListPage{}, "分享项查询响应过大"
	}
	return decodeShareListPage(body)
}

func decodeShareListPage(body []byte) (ShareListPage, string) {
	var page struct {
		Errno   *int              `json:"errno"`
		List    []json.RawMessage `json:"list"`
		HasMore json.RawMessage   `json:"has_more"`
	}
	if err := json.Unmarshal(body, &page); err != nil || page.Errno == nil {
		return ShareListPage{}, "返回json解析错误"
	}
	if code := *page.Errno; code != 0 {
		if code == 8001 {
			return ShareListPage{}, "已触发验证, 请稍后再试"
		}
		return ShareListPage{}, fmt.Sprintf("未知错误, 错误码%d", code)
	}
	if page.List == nil { // 只接受显式数组；空数组正常，缺字段或 null 不正常。
		return ShareListPage{}, "分享列表响应缺少列表数组"
	}

	result := ShareListPage{Items: make([]ShareListItem, 0, len(page.List))}
	switch string(page.HasMore) {
	case "": // The upstream API does not always provide this field.
	case "false", "0":
		result.More = new(false)
	case "true", "1":
		result.More = new(true)
	default:
		return ShareListPage{}, "分享列表响应包含无效分页标记"
	}
	for _, raw := range page.List {
		var item struct {
			FsID        int64  `json:"fs_id"`
			Path        string `json:"path"`
			Filename    string `json:"server_filename"`
			Size        *int64 `json:"size"`
			IsDir       *int   `json:"isdir"`
			MD5         string `json:"md5"`
			ServerMtime int64  `json:"server_mtime"`
		}
		if err := json.Unmarshal(raw, &item); err != nil ||
			item.FsID <= 0 || item.IsDir == nil || (*item.IsDir != 0 && *item.IsDir != 1) ||
			!strings.HasPrefix(item.Path, "/") || path.Clean(item.Path) != item.Path || item.Path == "/" ||
			item.Filename == "" || item.Filename == "." || item.Filename == ".." || strings.Contains(item.Filename, "/") ||
			(item.Size == nil && *item.IsDir == 0) || (item.Size != nil && *item.Size < 0) {
			return ShareListPage{}, "分享列表响应包含无效条目"
		}
		record := ShareListItem{
			FsID: item.FsID, Path: item.Path, Filename: item.Filename,
			IsDir: *item.IsDir == 1, MD5: item.MD5, ServerMtime: item.ServerMtime,
		}
		if item.Size != nil {
			record.Size = *item.Size
		}
		result.Items = append(result.Items, record)
	}
	return result, ""
}
