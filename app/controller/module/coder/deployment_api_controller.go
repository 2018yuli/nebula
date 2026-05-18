package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// DeploymentDataApi returns deployment settings as JSON.
func DeploymentDataApi(r *ghttp.Request) {
	response.SucessResp(r).SetData(coderService.DeploymentData()).WriteJsonExit()
}
