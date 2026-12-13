package types

import "fspbx/internal/pbx/service"

// GetTrafficReportReq 话务统计查询；时间缺省为最近 7 天。
type GetTrafficReportReq struct {
	StartTime string `form:"startTime,optional"`
	EndTime   string `form:"endTime,optional"`
	Context   string `form:"context,optional"`
}

type TrafficReportResp struct {
	Report *service.TrafficReport `json:"report"`
}
