package downloader

import "testing"

func TestIsLeftWorkersAllFailed(t *testing.T) {
	for _, tt := range []struct {
		name  string
		codes []StatusCode
		want  bool
	}{
		{name: "no workers"},
		{name: "all completed", codes: []StatusCode{StatusCodeSucceeded, StatusCodeCanceled}},
		{name: "one still active", codes: []StatusCode{StatusCodeFailed, StatusCodeDownloading}},
		{name: "all remaining failed", codes: []StatusCode{StatusCodeSucceeded, StatusCodeFailed, StatusCodeNetError}, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			monitor := NewMonitor()
			for i, code := range tt.codes {
				worker := NewWorker(i, "", nil)
				worker.status.SetStatusCode(code)
				monitor.Append(worker)
			}
			if got := monitor.IsLeftWorkersAllFailed(); got != tt.want {
				t.Errorf("IsLeftWorkersAllFailed() = %v, want %v", got, tt.want)
			}
		})
	}
}
