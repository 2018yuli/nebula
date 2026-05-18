package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// WorkspaceList renders the workspace list page.
func WorkspaceList(r *ghttp.Request) {
	response.BuildTpl(r, "coder/workspaces.html").WriteTpl(coderService.WorkspaceListData(r.Session))
}

// WorkspaceDetail renders a single workspace page.
func WorkspaceDetail(r *ghttp.Request) {
	response.BuildTpl(r, "coder/workspace_detail.html").WriteTpl(coderService.WorkspaceDetailData(r.GetQueryString("name"), r.Session))
}
