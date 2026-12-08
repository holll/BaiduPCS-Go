package pcscommand

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs"
)

var (
	shareLinkPattern    = regexp.MustCompile(`(?i)https?://pan\.baidu\.com/[^\s<>，。；、“”]+`)
	shareFeaturePattern = regexp.MustCompile(`^1[0-9A-Za-z_-]{1,22}$`)
)

// parseShareLink also accepts pasted share text. Keep the whole query string
// so malformed or repeated pwd values cannot become a passwordless share.
func parseShareLink(params []string) (link, feature, code, errMsg string) {
	const invalid = "链接地址或提取码非法"
	if len(params) < 1 || len(params) > 2 {
		return "", "", "", invalid
	}
	link = strings.TrimSpace(params[0])
	parsed, err := url.Parse(link)
	if err != nil || parsed.Host == "" {
		if strings.HasPrefix(strings.ToLower(link), "pan.baidu.com/") && !strings.ContainsAny(link, " \t\r\n") {
			link = "https://" + link
		} else if match := shareLinkPattern.FindString(link); match != "" {
			link = match
		}
		parsed, err = url.Parse(link)
	}
	if err != nil {
		return "", "", "", "链接格式非法"
	}
	if len(params) == 1 && (strings.Contains(link, "bdlink=") || !strings.Contains(strings.ToLower(link), "pan.baidu.com/")) {
		return "", "", "", "秒传已不再被支持"
	}
	if !strings.EqualFold(parsed.Hostname(), "pan.baidu.com") || parsed.User != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return "", "", "", invalid
	}
	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return "", "", "", invalid
	}
	if values, present := query["pwd"]; present {
		if len(values) != 1 || len(values[0]) != 4 {
			return "", "", "", invalid
		}
		code = values[0]
	}
	if len(params) == 2 && params[1] != "" {
		code = params[1]
		if len(code) != 4 {
			return "", "", "", invalid
		}
	}

	feature = path.Base(parsed.Path)
	if feature == "init" {
		feature = "1" + query.Get("surl")
	}
	if !shareFeaturePattern.MatchString(feature) {
		return "", "", "", invalid
	}
	return link, feature, code, ""
}

func accessShare(pcs *baidupcs.BaiduPCS, link, feature, code string) (map[string]string, string) {
	tokens := pcs.AccessSharePage(feature, true)
	if tokens["ErrMsg"] != "0" {
		return nil, tokens["ErrMsg"]
	}
	if code != "" {
		verifyURL := pcs.GenerateShareQueryURL("verify", map[string]string{
			"shareid":    tokens["shareid"],
			"time":       strconv.FormatInt(time.Now().UnixMilli(), 10),
			"clienttype": "1",
			"uk":         tokens["share_uk"],
		}).String()
		res := pcs.PostShareQuery(verifyURL, link, map[string]string{
			"pwd":       code,
			"vcode":     "null",
			"vcode_str": "null",
			"bdstoken":  tokens["bdstoken"],
		})
		if res["ErrMsg"] != "0" {
			return nil, res["ErrMsg"]
		}
	}

	pcs.UpdatePCSCookies(true)
	tokens = pcs.AccessSharePage(feature, false)
	if tokens["ErrMsg"] != "0" {
		return nil, tokens["ErrMsg"]
	}
	return tokens, ""
}

// RunShareTransfer 执行分享链接转存到网盘
func RunShareTransfer(params []string, opt *baidupcs.TransferOption) {
	link, featureStr, code, errMsg := parseShareLink(params)
	if errMsg != "" {
		fmt.Printf("%s失败: %s\n", baidupcs.OperationShareFileSavetoLocal, errMsg)
		return
	}
	runShareTransfer(GetBaiduPCS(), link, featureStr, code, opt)
}

func runShareTransfer(pcs *baidupcs.BaiduPCS, link, featureStr, code string, opt *baidupcs.TransferOption) {
	tokens, errMsg := accessShare(pcs, link, featureStr, code)
	if errMsg != "" {
		fmt.Printf("%s失败: %s\n", baidupcs.OperationShareFileSavetoLocal, errMsg)
		return
	}
	featureMap := map[string]string{
		"bdstoken": tokens["bdstoken"],
		"root":     "1",
		"web":      "5",
		"app_id":   baidupcs.PanAppID,
		"shorturl": featureStr[1:],
		"channel":  "chunlei",
	}
	if opt.List {
		runShareFileList(pcs, featureStr, tokens, featureMap)
		return
	}
	queryShareInfoUrl := pcs.GenerateShareQueryURL("list", featureMap).String()
	transMetas := pcs.ExtractShareInfo(queryShareInfoUrl, tokens["shareid"], tokens["share_uk"], tokens["bdstoken"])

	if transMetas["ErrMsg"] != "success" {
		fmt.Printf("%s失败: %s\n", baidupcs.OperationShareFileSavetoLocal, transMetas["ErrMsg"])
		return
	}

	// 如果指定了 fs_id, 覆盖解析结果
	if opt.FsID != "" {
		transMetas["fs_id"] = "[" + opt.FsID + "]"
		transMetas["filename"] = "user_specified_file" // 名字可能不准确，但不影响转存
		transMetas["item_num"] = "1"
	}

	transMetas["path"] = GetActiveUser().Workdir
	if transMetas["item_num"] != "1" && opt.Collect {
		transMetas["filename"] += "等文件"
		transMetas["path"] = path.Join(GetActiveUser().Workdir, transMetas["filename"])
		pcs.Mkdir(transMetas["path"])
	}
	transMetas["referer"] = "https://pan.baidu.com/s/" + featureStr
	pcs.UpdatePCSCookies(true)
	resp := pcs.GenerateRequestQuery("POST", transMetas)
	if resp["ErrNo"] != "0" {
		fmt.Printf("%s失败: %s\n", baidupcs.OperationShareFileSavetoLocal, resp["ErrMsg"])
		//if resp["ErrNo"] == "4" {
		//	transMetas["shorturl"] = featureStr
		//	pcs.SuperTransfer(transMetas, resp["limit"]) // 试验性功能, 当前未启用
		//}
		return
	}
	if opt.Collect {
		resp["filename"] = transMetas["filename"]
	}
	fmt.Printf("%s成功, 保存了%s到当前目录\n", baidupcs.OperationShareFileSavetoLocal, resp["filename"])
	if opt.Download {
		fmt.Println("10s后开始下载")
		time.Sleep(10 * time.Second)
		paths := strings.Split(resp["filenames"], ",")
		RunDownload(paths, nil)
	}
}
