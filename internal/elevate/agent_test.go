package elevate

import (
	"io"
	"net"
	"strings"
	"testing"
)

// TestAgentFraming 代理帧协议：net.Pipe 两端跑服务端处理与客户端请求。
// 未知动作也应回结果帧而不是断链；一请求一连接，逐连接复用代理。
func TestAgentFraming(t *testing.T) {
	for i := 0; i < 2; i++ {
		server, client := net.Pipe()
		go handleAgentConn(server)

		res, err := agentRequest(func() (io.ReadWriteCloser, error) {
			return client, nil
		}, Job{Action: "bogus"})
		client.Close()
		server.Close()
		if err != nil {
			t.Fatalf("round %d agentRequest: %v", i+1, err)
		}
		if !strings.Contains(res.Err, "未知任务") {
			t.Errorf("round %d: want unknown-action error, got %+v", i+1, res)
		}
	}
}

func TestRunJobUnknownAction(t *testing.T) {
	res := runJob(Job{Action: "bogus"})
	if !strings.Contains(res.Err, "未知任务: bogus") {
		t.Errorf("want unknown-action error, got %+v", res)
	}
}
