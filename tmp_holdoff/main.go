// 真机回归：用真实分机通道验证 callctl 的 hold/unhold/mute。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"fspbx/internal/callctl"
	"fspbx/internal/esl"
)

const (
	fsAddr   = "192.168.100.130:8021"
	fsPass   = "sg1000T"
	agentExt = "5001"
	agentNo  = "A5001"
)

type chRow struct {
	UUID   string `json:"uuid"`
	Name   string `json:"name"`
	CIDNum string `json:"cid_num"`
	Dest   string `json:"dest"`
}

func main() {
	ctx := context.Background()
	cli := esl.NewClient(esl.Config{Enabled: true, Addr: fsAddr, Password: fsPass})
	if err := cli.Start(ctx); err != nil {
		fmt.Println("FATAL:", err)
		os.Exit(1)
	}
	defer cli.Stop()
	for i := 0; i < 60; i++ {
		if cli.Status().Connected {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	fmt.Println("ESL connected")

	// 取真实分机 contact
	contact, _ := cli.Api(ctx, "sofia_contact */"+agentExt)
	contact = strings.TrimSpace(contact)
	fmt.Println("contact:", contact)

	ctl := callctl.New(cli)

	// 清理残留
	cli.Api(ctx, "uuid_kill 5001 cleanup NORMAL_CLEARING")
	time.Sleep(500 * time.Millisecond)

	// 造 loopback 主叫腿
	cli.Bgapi(ctx, "originate {origination_caller_id_number=1002,originate_timeout=30}loopback/app=park:default &park()")
	time.Sleep(2 * time.Second)

	// 造坐席腿（真实分机）
	cli.Bgapi(ctx, "originate {origination_caller_id_number=5001,origination_timeout=30}"+contact+" &park()")
	time.Sleep(6 * time.Second)

	// 用 json 格式取通道
	out, _ := cli.Api(ctx, "show channels as json")
	var payload struct {
		Rows []chRow `json:"rows"`
	}
	json.Unmarshal([]byte(strings.TrimSpace(out)), &payload)
	fmt.Println("\n通道列表:")
	var callerUUID, agentUUID string
	for _, r := range payload.Rows {
		fmt.Printf("  uuid=%s name=%s cid=%s dest=%s\n", r.UUID, r.Name, r.CIDNum, r.Dest)
		if strings.Contains(r.Name, "/"+agentExt+"@") {
			agentUUID = r.UUID
		}
		if strings.Contains(r.Name, "loopback/park-a") {
			callerUUID = r.UUID
		}
	}
	fmt.Println("\ncallerUUID:", callerUUID, " agentUUID:", agentUUID)

	if callerUUID == "" || agentUUID == "" {
		fmt.Println("FATAL: missing channels")
		os.Exit(1)
	}

	// 桥接
	br, _ := cli.Api(ctx, "uuid_bridge "+callerUUID+" "+agentUUID)
	fmt.Println("bridge:", strings.TrimSpace(br))
	time.Sleep(1500 * time.Millisecond)

	// 验证归属匹配
	fmt.Println("\n===== callctl.Channels =====")
	list, err := ctl.Channels(ctx, agentNo, agentExt)
	if err != nil {
		fmt.Println("Channels err:", err)
	} else {
		for _, ch := range list {
			fmt.Printf("  uuid=%s name=%s peer=%s\n", ch.UUID, ch.Name, ch.Peer)
		}
	}

	// Hold on
	fmt.Println("\n===== Hold on =====")
	out2, err := ctl.Hold(ctx, agentNo, agentExt, agentUUID, true)
	fmt.Printf("Hold(on) => out=%q err=%v\n", out2, err)
	time.Sleep(800 * time.Millisecond)
	out, _ = cli.Api(ctx, "uuid_getvar "+agentUUID+" current_application")
	fmt.Println("agent app:", strings.TrimSpace(out))

	// Hold off
	fmt.Println("\n===== Hold off =====")
	out2, err = ctl.Hold(ctx, agentNo, agentExt, agentUUID, false)
	fmt.Printf("Hold(off) => out=%q err=%v\n", out2, err)
	time.Sleep(800 * time.Millisecond)
	out, _ = cli.Api(ctx, "uuid_getvar "+agentUUID+" current_application")
	fmt.Println("agent app:", strings.TrimSpace(out))

	// Mute
	fmt.Println("\n===== Mute =====")
	out2, err = ctl.Mute(ctx, agentNo, agentExt, agentUUID, true)
	fmt.Printf("Mute(on) => out=%q err=%v\n", out2, err)
	out2, err = ctl.Mute(ctx, agentNo, agentExt, agentUUID, false)
	fmt.Printf("Mute(off) => out=%q err=%v\n", out2, err)

	// Cleanup
	fmt.Println("\n===== Cleanup =====")
	cli.Api(ctx, "uuid_kill "+callerUUID+" NORMAL_CLEARING")
	cli.Api(ctx, "uuid_kill "+agentUUID+" NORMAL_CLEARING")
	time.Sleep(time.Second)
	fmt.Println("DONE")
}
