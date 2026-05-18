package coder

import (
	"github.com/gogf/gf/net/ghttp"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// UserList renders the user administration page.
func UserList(r *ghttp.Request) {
	response.BuildTpl(r, "coder/users.html").WriteTpl(coderService.UserListData())
}
