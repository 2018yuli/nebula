package coder

import (
	"github.com/gogf/gf/net/ghttp"
	"github.com/gogf/gf/util/gconv"
	"nebula/app/model"
	coderModel "nebula/app/model/module/coder"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// ProjectListApi returns project management data as JSON.
func ProjectListApi(r *ghttp.Request) {
	response.SucessResp(r).SetData(coderService.ProjectListData(r.Session, r.GetQueryString("scope"))).WriteJsonExit()
}

// ProjectAddApi creates a project.
func ProjectAddApi(r *ghttp.Request) {
	var req *coderModel.ProjectAddReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Add).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	id, err := coderService.AddProject(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Add).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Add).SetData(id).WriteJsonExit()
}

// ProjectEditApi updates a project.
func ProjectEditApi(r *ghttp.Request) {
	var req *coderModel.ProjectEditReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	affected, err := coderService.EditProject(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Edit).SetData(affected).WriteJsonExit()
}

// ProjectDeleteApi soft-deletes a project.
func ProjectDeleteApi(r *ghttp.Request) {
	id := r.GetInt64("id")
	affected, err := coderService.DeleteProject(id, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Del).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Del).SetData(affected).WriteJsonExit()
}

// ProjectNoExistApi returns true when the project code is available.
func ProjectNoExistApi(r *ghttp.Request) {
	exists, err := coderService.ProjectNoExists(r.GetString("projectNo"), gconv.Int64(r.GetString("id")))
	if err != nil {
		response.ErrorResp(r).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetData(!exists).WriteJsonExit()
}

// ProjectNameExistApi returns true when the project name is available.
func ProjectNameExistApi(r *ghttp.Request) {
	exists, err := coderService.ProjectNameExists(r.GetString("projectName"), gconv.Int64(r.GetString("id")))
	if err != nil {
		response.ErrorResp(r).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetData(!exists).WriteJsonExit()
}
