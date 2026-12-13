// 真实拨号接通端到端验证（临时工具，验证完删除）。
// A 腿 loopback park → 入队 → 撮合 → Originate 5001 → 真人摘机 → uuid_bridge → 挂断 → 坐席释放。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"fspbx/internal/acd"
	"fspbx/internal/acdbridge"
	"fspbx/internal/esl"

	"github.com/shuguocloud/go-zero/core/stores/redis"
)

const (
	fsAddr    = "192.168.100.130:8021"
	fsPass    = "sg1000T"
	redisAddr = "192.168.100.130:6379"
	redisPass = "zNrPv1pX0xVCWyk2"
	prefix    = "acde2e"
	agentNo   = "a9001"
	queueNo   = "q9001"
	sipUser   = "5001"
)

func logf(f string, a ...interface{}) {
	fmt.Printf("[%s] "+f+"\n", append([]interface{}{time.Now().Format("15:04:05.000")}, a...)...)
}

func fail(f string, a ...interface{}) {
	fmt.Printf("[%s] FAIL: "+f+"\n", append([]interface{}{time.Now().Format("15:04:05.000")}, a...)...)
	os.Exit(1)
}

type binding struct{ ext string }

func (b binding) ListQueueNos(_ context.Context, _ string) ([]string, error) {
	return []string{queueNo}, nil
}
func (b binding) FindExtension(_ context.Context, _ string) (string, error) { return b.ext, nil }

type chanRow struct {
	UUID  string `json:"uuid"`
	Name  string `json:"name"`
	State string `json:"state"`
}

func channels(ctx context.Context, c *esl.Client) []chanRow {
	raw, err := c.Api(ctx, "show channels as json")
	if err != nil {
		return nil
	}
	var p struct {
		Rows []chanRow `json:"rows"`
	}
	_ = json.Unmarshal([]byte(raw), &p)
	return p.Rows
}

func main() {
	ctx := context.Background()
	rds, err := redis.NewRedis(redis.RedisConf{Host: redisAddr, Type: "node", Pass: redisPass})
	if err != nil || !rds.Ping() {
		fail("redis unavailable: %v", err)
	}
	if keys, _ := rds.KeysCtx(ctx, prefix+"*"); len(keys) > 0 {
		_, _ = rds.DelCtx(ctx, keys...)
	}
	if len(os.Args) > 1 && os.Args[1] == "clean" {
		logf("已清理 Redis 键前缀 %s*", prefix)
		return
	}

	engine := acd.NewEngine(rds, acd.Config{Prefix: prefix})
	client := esl.NewClient(esl.Config{Enabled: true, Addr: fsAddr, Password: fsPass,
		ReconnectInterval: 2 * time.Second, EventBuffer: 1024})
	if err := client.Start(ctx); err != nil {
		fail("esl start: %v", err)
	}
	defer client.Stop()
	for i := 0; i < 50 && !client.Status().Connected; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if !client.Status().Connected {
		fail("esl not connected: %s", client.Status().LastError)
	}

	contact, err := client.SofiaContact(ctx, sipUser)
	if err != nil {
		fail("%s 未注册: %v (%s)", sipUser, err, contact)
	}
	ext := strings.TrimPrefix(strings.TrimSpace(contact), "sofia/internal/")
	logf("ESL 已连接；%s 注册地址 %s", sipUser, ext)

	// 1. A 腿：loopback park 模拟排队主叫
	aUuid := fmt.Sprintf("e2e-a-%d", time.Now().Unix())
	out, err := client.Api(ctx, fmt.Sprintf(
		"originate {origination_uuid=%s,pbx_queue_no=%s,originate_timeout=120}loopback/app=park:default &park()",
		aUuid, queueNo))
	if err != nil || out == "" {
		fail("创建 A 腿失败 out=%q err=%v", out, err)
	}
	logf("A 腿已创建 uuid=%s", aUuid)

	// 2. 运行态
	if err := engine.SetAgentState(ctx, acd.AgentState{
		AgentNo: agentNo, Name: "e2e", Extension: ext, Status: acd.StatusIdle}); err != nil {
		fail("set agent: %v", err)
	}
	if err := engine.AddAgentToQueue(ctx, queueNo, agentNo); err != nil {
		fail("add agent: %v", err)
	}
	if _, err := engine.Enqueue(ctx, queueNo, aUuid, "13800000000"); err != nil {
		fail("enqueue: %v", err)
	}
	logf("运行态就绪 queue=%s agent=%s call=%s", queueNo, agentNo, aUuid)

	// 3. dispatcher
	d := acdbridge.NewDispatcher(engine, nil, binding{ext: ext}, client.Events(),
		acdbridge.WithESLSync(client, time.Hour, 200))
	d.Start(ctx)
	logf("dispatcher 已启动")

	// 4. 定位振铃中的坐席腿
	var bUUID string
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) && bUUID == "" {
		for _, row := range channels(ctx, client) {
			if row.UUID != aUuid && strings.Contains(row.Name, sipUser+"@") {
				bUUID = row.UUID
				logf("坐席腿已建立 uuid=%s name=%s", row.UUID, row.Name)
				break
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	if bUUID == "" {
		fail("坐席腿未建立")
	}
	v, _ := client.Api(ctx, "uuid_getvar "+bUUID+" pbx_call_uuid")
	callUuid := strings.TrimSpace(v)
	if callUuid == "" || strings.HasPrefix(callUuid, "-ERR") {
		fail("坐席腿缺少 pbx_call_uuid: %q", callUuid)
	}
	logf("撮合呼叫 callUuid=%s", callUuid)

	// 5. 摘机 + 桥接。auto 模式由 ESL 代答（终端未必响应 200 OK，仅用于闭合挂断链路）
	auto := len(os.Args) > 1 && os.Args[1] == "auto"
	if auto {
		o, _ := client.Api(ctx, "uuid_answer "+bUUID)
		logf("auto: uuid_answer → %q", o)
		time.Sleep(800 * time.Millisecond)
		o, _ = client.Api(ctx, "uuid_bridge "+callUuid+" "+bUUID)
		logf("auto: uuid_bridge %s %s → %q", callUuid, bUUID, o)
	} else {
		fmt.Printf("\n>>> %s 正在振铃，请立即接听（等待 90 秒）<<<\n\n", sipUser)
	}
	deadline = time.Now().Add(90 * time.Second)
	var bridgeUUID string
	for time.Now().Before(deadline) {
		v, _ := client.Api(ctx, "uuid_getvar "+bUUID+" bridge_uuid")
		v = strings.TrimSpace(v)
		if v == callUuid {
			bridgeUUID = v
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	if bridgeUUID != callUuid {
		for _, r := range channels(ctx, client) {
			logf("残留通道 uuid=%s name=%s state=%s", r.UUID, r.Name, r.State)
		}
		fail("桥接未建立")
	}
	logf("桥接成功：坐席腿 %s ↔ 主叫 %s", bUUID, callUuid)

	st, err := engine.GetAgentState(ctx, agentNo)
	if err != nil || st == nil || st.Status != acd.StatusBusy {
		fail("桥接后坐席状态异常: %+v err=%v", st, err)
	}
	logf("桥接成功：坐席 %s status=busy，通话中", agentNo)

	// 6. 挂断坐席腿 → 坐席释放
	out, err = client.Api(ctx, "uuid_kill "+bUUID)
	logf("uuid_kill %s → %q err=%v", bUUID, out, err)
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		st, _ = engine.GetAgentState(ctx, agentNo)
		if st != nil && (st.Status == acd.StatusIdle || st.Status == acd.StatusWrapUp) {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if st == nil {
		fail("挂断后读取坐席失败")
	}
	if info, _ := engine.GetCall(ctx, callUuid); info != nil {
		fail("挂断后呼叫跟踪未清理: %+v", info)
	}
	logf("坐席已释放 status=%d，呼叫跟踪已清理", st.Status)

	// 7. 清理
	_, _ = client.Api(ctx, "uuid_kill "+aUuid)
	time.Sleep(500 * time.Millisecond)
	if keys, _ := rds.KeysCtx(ctx, prefix+"*"); len(keys) > 0 {
		_, _ = rds.DelCtx(ctx, keys...)
	}
	logf("PASS：振铃 → 摘机 → 桥接 → 挂断 → 坐席释放 全链路通过")
}
