package coder

import (
	"github.com/gogf/gf/net/ghttp"
	"nebula/app/model"
	coderModel "nebula/app/model/module/coder"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// TemplateListApi returns template list data as JSON.
func TemplateListApi(r *ghttp.Request) {
	response.SucessResp(r).SetData(coderService.TemplateListData(r.Session)).WriteJsonExit()
}

// TemplateAddApi creates a template.
func TemplateAddApi(r *ghttp.Request) {
	var req *coderModel.TemplateAddReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Add).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	id, err := coderService.AddTemplate(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Add).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Add).SetData(id).WriteJsonExit()
}

// TemplateEditApi updates a template.
func TemplateEditApi(r *ghttp.Request) {
	var req *coderModel.TemplateEditReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	affected, err := coderService.EditTemplate(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Edit).SetData(affected).WriteJsonExit()
}

// TemplateDeleteApi deletes a template.
func TemplateDeleteApi(r *ghttp.Request) {
	name := r.GetString("name")
	affected, err := coderService.DeleteTemplate(name, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Del).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Del).SetData(affected).WriteJsonExit()
}
