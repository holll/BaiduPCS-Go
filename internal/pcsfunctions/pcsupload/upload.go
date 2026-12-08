package pcsupload

import (
	"context"
	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs"
	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs/pcserror"
	"github.com/qjfoidnh/BaiduPCS-Go/internal/pcsconfig"
	"github.com/qjfoidnh/BaiduPCS-Go/requester"
	"github.com/qjfoidnh/BaiduPCS-Go/requester/multipartreader"
	"github.com/qjfoidnh/BaiduPCS-Go/requester/rio"
	"github.com/qjfoidnh/BaiduPCS-Go/requester/uploader"
	"io"
	"net/http"
	"sync"
	"time"
)

type (
	PCSUpload struct {
		pcs        *baidupcs.BaiduPCS
		targetPath string
	}

	EmptyReaderLen64 struct {
	}
)

var (
	uploadClient     *requester.HTTPClient
	uploadClientOnce sync.Once
)

func getUploadClient(jar http.CookieJar) *requester.HTTPClient {
	uploadClientOnce.Do(func() {
		uploadClient = pcsconfig.Config.PCSHTTPClient()
		uploadClient.SetCookiejar(jar)
		uploadClient.SetTimeout(200 * time.Second)
	})
	return uploadClient
}

var pcsPeriod = 256 // 上传多少个分片更换一次pcsHost

func (e EmptyReaderLen64) Read(p []byte) (n int, err error) {
	return 0, io.EOF
}

func (e EmptyReaderLen64) Len() int64 {
	return 0
}

func NewPCSUpload(pcs *baidupcs.BaiduPCS, targetPath string) uploader.MultiUpload {
	return &PCSUpload{
		pcs:        pcs,
		targetPath: targetPath,
	}
}

func (pu *PCSUpload) lazyInit() {
	if pu.pcs == nil {
		pu.pcs = &baidupcs.BaiduPCS{}
	}
}

// Precreate 上传前准备, 获取本次上传用的pcs服务器
func (pu *PCSUpload) Precreate() (originPCSHost string, pcsError pcserror.Error) {
	originPCSHost = pu.pcs.GetPCSAddr()
	_, newPCSHost := pu.pcs.GetRandomPCSHost()
	pu.pcs.SetPCSAddr(newPCSHost)
	return
}

func (pu *PCSUpload) TmpFile(ctx context.Context, uploadId, targetPath string, partSeq int, partOffset int64, r rio.ReaderLen64) (checksum string, uperr error) {
	pu.lazyInit()

	var terminated bool

	// 每上传一定量分片切换一次动态pcs addr
	if partSeq%pcsPeriod == pcsPeriod-1 {
		go func() {
			_, newPCSHost := pu.pcs.GetRandomPCSHost()
			pu.pcs.SetPCSAddr(newPCSHost)
		}()
	}

	checksum, pcsError := pu.pcs.UploadTmpFile(uploadId, targetPath, partSeq, partOffset, func(uploadURL string, jar http.CookieJar) (resp *http.Response, err error) {

		mr := multipartreader.NewMultipartReader()
		mr.AddFormFile("uploadedfile", "", r)
		mr.CloseMultipart()

		cli := getUploadClient(jar)
		resp, err = cli.ReqWithContext(ctx, http.MethodPost, uploadURL, mr, nil)
		if resp != nil {
			switch resp.StatusCode {
			case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestEntityTooLarge:
				terminated = true
			}
		}
		return
	})

	if terminated {
		return checksum, &uploader.MultiError{Terminated: true, Err: pcsError}
	}

	return checksum, pcsError
}

func (pu *PCSUpload) CreateSuperFile(pcsHost, policy, uploadId string, fileSize int64, checksumMap map[int]string) (err error) {
	pu.lazyInit()
	pu.pcs.SetPCSAddr(pcsHost) // 恢复默认pcs服务器
	return pu.pcs.UploadCreateSuperFile(uploadId, policy, fileSize, pu.targetPath, checksumMap)
}
