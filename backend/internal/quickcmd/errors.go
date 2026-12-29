package quickcmd

import "errors"

var (
	errEmptyField      = errors.New("名称和命令不能为空")
	errGroupNotFound   = errors.New("分组不存在")
	errGroupNameLong   = errors.New("分组名称不能超过10个字")
	errCommandNameLong = errors.New("指令名称不能超过30个字")
)
