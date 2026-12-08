package uploader

import (
	"github.com/qjfoidnh/BaiduPCS-Go/requester/transfer"
)

type (
	// BlockState 文件区块信息
	BlockState struct {
		ID       int            `json:"id"`
		Range    transfer.Range `json:"range"`
		CheckSum string         `json:"checksum"`
	}

	// InstanceState 上传断点续传信息
	InstanceState struct {
		BlockList []*BlockState `json:"block_list"`
		Uploadid  string        `json:"uploadid"`
	}
)

func (muer *MultiUploader) getWorkerListByInstanceState(is *InstanceState) workerList {
	workers := make(workerList, 0, len(is.BlockList))
	for _, blockState := range is.BlockList {
		block := newFileBlock(muer.file, blockState.Range, muer.speedsStat, muer.rateLimit)
		if blockState.CheckSum != "" {
			// 已完成分片计入进度，但不会入队读取。
			block.readed.Store(block.Len())
		}
		workers = append(workers, &worker{
			id:         blockState.ID,
			partOffset: blockState.Range.Begin,
			splitUnit:  block,
			checksum:   blockState.CheckSum,
		})
	}
	return workers
}
