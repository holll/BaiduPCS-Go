package pcscommand

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path"
	"strconv"
	"time"

	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs"
)

const (
	shareListJSONPrefix = "SHARE-LIST-JSON "
	shareListPageSize   = 100
	shareListMaxReqs    = 200
	shareListMaxEntries = 20000
	shareListInterval   = 300 * time.Millisecond
)

type shareListEntry struct {
	FsID        int64  `json:"fs_id"`
	Path        string `json:"path"` // Relative to the shared root, starting with '/'.
	Filename    string `json:"server_filename"`
	Size        int64  `json:"size"`
	IsDir       bool   `json:"isdir"`
	MD5         string `json:"md5,omitempty"`
	ServerMtime int64  `json:"server_mtime"`
}

type shareListResult struct {
	ShortURL  string           `json:"shorturl"`
	ShareID   string           `json:"shareid"`
	ShareUK   string           `json:"share_uk"`
	FileCount int              `json:"file_count"`
	DirCount  int              `json:"dir_count"`
	TotalSize int64            `json:"total_size"`
	Requests  int              `json:"requests"`
	Truncated bool             `json:"truncated"`
	SubdirErr int              `json:"subdir_errors"`
	Complete  bool             `json:"complete"`
	Files     []shareListEntry `json:"files"`
}

type shareListDirectory struct{ source, relative string }

type shareLister struct {
	fetchPage func(map[string]string) (baidupcs.ShareListPage, string)
	pause     func()
	maxReqs   int
	maxItems  int
	seenID    map[int64]struct{}
	seenPath  map[string]struct{}
	pending   []shareListDirectory
	res       shareListResult
}

func (l *shareLister) collect(rootParams map[string]string) (shareListResult, string) {
	l.res.Files = []shareListEntry{}
	l.seenID = make(map[int64]struct{})
	l.seenPath = make(map[string]struct{})
	if errMsg := l.listDirectory(shareListDirectory{}, rootParams); errMsg != "" {
		return l.res, errMsg
	}
	for n := 0; n < len(l.pending) && !l.res.Truncated; n++ {
		dir := l.pending[n]
		params := map[string]string{
			"uk": l.res.ShareUK, "shareid": l.res.ShareID, "dir": dir.source,
			"order": "other", "desc": "1", "showempty": "0", "web": "1",
			"channel": "chunlei", "clienttype": "0", "app_id": baidupcs.PanAppID,
			"bdstoken": rootParams["bdstoken"],
		}
		if errMsg := l.listDirectory(dir, params); errMsg != "" {
			l.res.SubdirErr++
			fmt.Fprintf(os.Stderr, "列子目录失败（跳过）: %q: %s\n", dir.relative, errMsg)
		}
	}
	l.res.Complete = !l.res.Truncated && l.res.SubdirErr == 0
	return l.res, ""
}

func (l *shareLister) listDirectory(dir shareListDirectory, params map[string]string) string {
	params = maps.Clone(params)
	params["num"] = strconv.Itoa(shareListPageSize)
	for n := 1; ; n++ {
		if l.res.Requests >= l.maxReqs {
			l.res.Truncated = true
			return ""
		}
		if l.res.Requests > 0 && l.pause != nil {
			l.pause()
		}
		l.res.Requests++
		params["page"] = strconv.Itoa(n)
		page, errMsg := l.fetchPage(params)
		if errMsg != "" {
			return errMsg
		}
		for _, item := range page.Items {
			if len(l.res.Files) >= l.maxItems {
				l.res.Truncated = true
				return ""
			}
			relative := path.Join("/", dir.relative, item.Filename)
			if _, duplicate := l.seenID[item.FsID]; duplicate {
				return "分享列表分页返回重复条目"
			}
			if _, duplicate := l.seenPath[relative]; duplicate {
				return "分享列表包含重复路径"
			}
			if dir.source != "" && path.Dir(item.Path) != dir.source {
				return "分享列表返回不属于当前目录的条目"
			}
			if !item.IsDir && item.Size > math.MaxInt64-l.res.TotalSize {
				return "分享文件总大小溢出"
			}
			l.seenID[item.FsID], l.seenPath[relative] = struct{}{}, struct{}{}
			l.res.Files = append(l.res.Files, shareListEntry{
				FsID: item.FsID, Path: relative, Filename: item.Filename, Size: item.Size,
				IsDir: item.IsDir, MD5: item.MD5, ServerMtime: item.ServerMtime,
			})
			if item.IsDir {
				l.res.DirCount++
				l.pending = append(l.pending, shareListDirectory{source: item.Path, relative: relative})
			} else {
				l.res.FileCount++
				l.res.TotalSize += item.Size
			}
		}
		if page.More != nil {
			if !*page.More {
				return ""
			}
			if len(page.Items) == 0 {
				return "分享列表分页标记与空列表不一致"
			}
		} else if len(page.Items) < shareListPageSize {
			return ""
		}
	}
}

func runShareFileList(pcs *baidupcs.BaiduPCS, feature string, tokens, rootParams map[string]string) {
	referer := "https://pan.baidu.com/s/" + feature
	l := shareLister{
		fetchPage: func(params map[string]string) (baidupcs.ShareListPage, string) {
			return pcs.GetShareListPage(pcs.GenerateShareQueryURL("list", params).String(), referer)
		},
		pause:   func() { time.Sleep(shareListInterval) },
		maxReqs: shareListMaxReqs, maxItems: shareListMaxEntries,
		res: shareListResult{ShortURL: feature[1:], ShareID: tokens["shareid"], ShareUK: tokens["share_uk"]},
	}
	res, errMsg := l.collect(rootParams)
	if errMsg != "" {
		fmt.Printf("%s失败: %s\n", baidupcs.OperationShareFileSavetoLocal, errMsg)
		return
	}
	out, err := json.Marshal(res)
	if err != nil {
		fmt.Printf("%s失败: 清单序列化错误 %s\n", baidupcs.OperationShareFileSavetoLocal, err)
		return
	}
	fmt.Println(shareListJSONPrefix + string(out))
}
