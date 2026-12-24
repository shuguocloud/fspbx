package service

// 角色 → 权限点映射。
//
// 前端 /auth/permissions 拉取后用于菜单与按钮显隐；后端接口级鉴权由
// middleware/rbac.go 按角色等级拦截，权限点本身不参与后端判定，
// 但必须与前端 src/store/permission.ts 的兜底表保持一致。
var rolePermissions = map[string][]string{
	RoleAdmin: {"*"},
	RoleOperator: {
		"extension.view", "extension.add", "extension.edit", "extension.delete",
		"device.view", "device.add", "device.edit", "device.delete", "device.provision",
		"gateway.view", "gateway.add", "gateway.edit", "gateway.delete",
		"agent.view", "agent.add", "agent.edit", "agent.delete",
		"queue.view", "queue.add", "queue.edit", "queue.delete",
		"queueOverflow.view", "queueOverflow.add", "queueOverflow.edit", "queueOverflow.delete",
		"skill.view", "skill.add", "skill.edit", "skill.delete",
		"xmlconfig.view", "xmlconfig.add", "xmlconfig.edit", "xmlconfig.delete",
		"dialplan.view", "dialplan.add", "dialplan.edit", "dialplan.delete",
		"lcr.view", "lcr.add", "lcr.edit", "lcr.delete",
		"transfer.view", "transfer.add", "transfer.edit", "transfer.delete",
		"cdr.view", "cdr.export", "fs.view", "fs.operate",
		"recording.view", "recording.download",
		"ivr.view", "ivr.add", "ivr.edit", "ivr.delete",
		// S4：振铃组 / 时间条件 / 语音信箱 / 系统参数 / 录音元数据
		"ringgroup.view", "ringgroup.add", "ringgroup.edit", "ringgroup.delete",
		"timecondition.view", "timecondition.add", "timecondition.edit", "timecondition.delete",
		// C4：会议管理
		"conference.view", "conference.add", "conference.edit", "conference.delete",
		// C8：号码黑白名单
		"numberfilter.view", "numberfilter.add", "numberfilter.edit", "numberfilter.delete",
		// C7：等待音目录
		"moh.view", "moh.add", "moh.edit", "moh.delete",
		// C9：软电话（只读接入参数）
		"softphone.view",
		// C12：寻呼组
		"paging.view", "paging.add", "paging.edit", "paging.delete",
		// M3.1：计费（费率维护 + 结算 + 账单查看）
		"billing.view", "billing.add", "billing.edit", "billing.delete", "billing.settle",
		"voicemail.view", "voicemail.add", "voicemail.edit", "voicemail.delete",
		"systemparam.view", "systemparam.edit",
		"recordingmeta.view",
		"stats.view",
	},
	RoleViewer: {
		"extension.view", "device.view", "agent.view", "queue.view",
		"queueOverflow.view",
		"skill.view",
		"gateway.view", "xmlconfig.view", "dialplan.view", "lcr.view",
		"transfer.view", "cdr.view", "fs.view",
		"recording.view", "ivr.view", "stats.view",
		// S4：只读
		"ringgroup.view", "timecondition.view", "voicemail.view",
		"conference.view",
		"numberfilter.view",
		"moh.view",
		// C9：软电话接入参数
		"softphone.view",
		// C12：寻呼组
		"paging.view",
		// M3.1：计费（只读账单；费率维护与结算属于写操作）
		"billing.view",
		"systemparam.view", "recordingmeta.view",
	},
}

// PermissionsForRole 返回角色对应权限点；未知角色按只读（viewer）处理。
func PermissionsForRole(role string) []string {
	if list, ok := rolePermissions[role]; ok {
		return append([]string{}, list...)
	}

	return append([]string{}, rolePermissions[RoleViewer]...)
}
