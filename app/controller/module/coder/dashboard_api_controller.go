package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// DashboardDataApi returns the dashboard payload as JSON.
func DashboardDataApi(r *ghttp.Request) {
	response.SucessResp(r).SetData(coderService.DashboardData(r.Session)).WriteJsonExit()
}
