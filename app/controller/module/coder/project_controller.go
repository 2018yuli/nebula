package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// ProjectList renders the project management page.
func ProjectList(r *ghttp.Request) {
	response.BuildTpl(r, "coder/projects.html").WriteTpl(coderService.ProjectListData(r.Session, r.GetQueryString("scope")))
}
