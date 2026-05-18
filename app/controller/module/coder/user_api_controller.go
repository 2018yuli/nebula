package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// UserListApi returns user list data as JSON.
func UserListApi(r *ghttp.Request) {
	response.SucessResp(r).SetData(coderService.UserListData()).WriteJsonExit()
}
