package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// TaskList renders the task management page.
func TaskList(r *ghttp.Request) {
	response.BuildTpl(r, "coder/tasks.html").WriteTpl(coderService.TaskListData(r.Session, r.GetQueryString("scope"), r.GetInt64("projectId")))
}
