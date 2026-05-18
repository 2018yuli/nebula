package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// Deployment renders the deployment settings page.
func Deployment(r *ghttp.Request) {
	response.BuildTpl(r, "coder/deployment.html").WriteTpl(coderService.DeploymentData())
}
