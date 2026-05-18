package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// Dashboard renders the top-level Coder-inspired landing page.
func Dashboard(r *ghttp.Request) {
	response.BuildTpl(r, "coder/dashboard.html").WriteTpl(coderService.DashboardData(r.Session))
}
