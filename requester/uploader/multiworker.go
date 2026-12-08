package uploader

import (
	"context"
	"errors"
	"io"

	"github.com/oleiade/lane"
	"github.com/qjfoidnh/BaiduPCS-Go/pcsutil/waitgroup"
)

type (
	worker struct {
		id         int
		partOffset int64
		splitUnit  *fileBlock
		checksum   string
	}

	workerList []*worker
)

func (werl *workerList) Readed() int64 {
	var readed int64
	for _, wer := range *werl {
		readed += wer.splitUnit.Readed()
	}
	return readed
}

func (muer *MultiUploader) upload() (uperr error) {
	originPCSHost, err := muer.multiUpload.Precreate()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rateLimit := muer.rateLimit
	go func() {
		select {
		case <-muer.canceled:
			// Unblock any Read waiting in the limiter before closing its body.
			if rateLimit != nil {
				rateLimit.Stop()
			}
			cancel()
		case <-ctx.Done():
		}
	}()

	uploadDeque := lane.NewDeque()
	checksumMap := make(map[int]string, len(muer.workers)) // key: wer.id, value: checksum

	// 加入队列
	for _, wer := range muer.workers {
		if wer.checksum == "" {
			uploadDeque.Append(wer)
		} else {
			checksumMap[wer.id] = wer.checksum
		}
	}

	for {
		wg := waitgroup.NewWaitGroup(muer.config.Parallel)
		for {
			if muer.isStopping() {
				break
			}

			e := uploadDeque.Shift()
			if e == nil { // 任务为空
				break
			}

			wer := e.(*worker)
			wg.AddDelta()
			if muer.isStopping() { // 等待并发槽位期间可能已请求停止
				wg.Done()
				break
			}
			go func() {
				defer wg.Done()
				checksum, terr := muer.uploadBlock(ctx, wer)
				if terr != nil {
					if me, ok := errors.AsType[*MultiError](terr); ok {
						if me.Terminated { // 终止
							muer.closeCanceledOnce.Do(func() { // 只关闭一次
								uperr = me.Err
								close(muer.canceled)
							})
							return
						}
					}

					if muer.isStopping() { // 停止时失败的分片不再重试
						return
					}
					uploaderVerbose.Warnf("upload err: %s, id: %d\n", terr, wer.id)
					wer.splitUnit.Seek(0, io.SeekStart)
					uploadDeque.Append(wer)
					return
				}
				muer.checksumMu.Lock()
				wer.checksum = checksum
				checksumMap[wer.id] = checksum // 记录成功任务的 checksum
				muer.checksumMu.Unlock()

				// 通知更新
				select {
				case muer.updateInstanceStateChan <- struct{}{}:
				default:
				}
			}()
		}
		wg.Wait()

		if muer.isStopping() {
			break
		}

		// 没有任务了
		if uploadDeque.Size() == 0 {
			break
		}
	}

	select {
	case <-muer.canceled:
		if uperr != nil {
			return uperr
		}
		return context.Canceled
	default:
	}

	if muer.isStopped() { // 优雅停止: 文件未完整上传, 不合并 superfile, 交由断点续传处理
		return context.Canceled
	}

	cerr := muer.multiUpload.CreateSuperFile(originPCSHost, muer.config.Policy, muer.uploadID(), muer.file.Len(), checksumMap)
	if cerr != nil {
		return cerr
	}

	return
}

func (muer *MultiUploader) isStopping() bool {
	select {
	case <-muer.canceled:
		return true
	case <-muer.stopped:
		return true
	default:
		return false
	}
}

func (muer *MultiUploader) uploadBlock(ctx context.Context, wer *worker) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	attempt := &blockAttempt{fileBlock: wer.splitUnit}
	defer attempt.close()
	defer cancel()

	var checksum string
	var err error
	done := make(chan struct{})
	uploadID := muer.uploadID()
	go func() {
		defer close(done)
		if err = ctx.Err(); err != nil {
			return
		}
		checksum, err = muer.multiUpload.TmpFile(ctx, uploadID, muer.targetPath, wer.id, wer.partOffset, attempt)
	}()
	select {
	case <-done:
		return checksum, err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
