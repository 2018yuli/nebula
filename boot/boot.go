package boot

import (
	"github.com/gogf/gf/os/gview"
	"nebula/app/service/system/config"
	dbservice "nebula/app/service/system/database"
	"nebula/app/service/system/dict"
	"nebula/app/service/system/permission"
)

func init() {
	dbservice.StartSQLiteMaintenance()
	gview.Instance().BindFuncMap(gview.FuncMap{
		"hasPermi":          permission.HasPermi,
		"getPermiButton":    permission.GetPermiButton,
		"getDictLabel":      dict.GetDictLabel,
		"getDictTypeSelect": dict.GetDictTypeSelect,
		"getDictTypeRadio":  dict.GetDictTypeRadio,
		"getDictTypeData":   dict.GetDictTypeData,
		"ossUrl":            config.GetOssUrl,
	})
}
