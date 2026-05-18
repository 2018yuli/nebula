package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// TemplateList renders the template list page.
func TemplateList(r *ghttp.Request) {
	response.BuildTpl(r, "coder/templates.html").WriteTpl(coderService.TemplateListData(r.Session))
}
