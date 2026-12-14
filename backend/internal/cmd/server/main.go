package main

import (
	"context"

	"github.com/go-kratos/kratos/v3/log"
	configv1 "github.com/liujitcn/kratos-kit/api/gen/go/config/v1"
	"github.com/liujitcn/kratos-kit/bootstrap"
	_const "github.com/liujitcn/kratos-kube/backend/internal/const"

	// 注册 MySQL 数据库驱动和 Zap 日志实现。
	_ "github.com/liujitcn/kratos-kit/database/gorm/driver/mysql"
	_ "github.com/liujitcn/kratos-kit/logger/zap"
)

// main 初始化应用信息并启动服务，启动失败时终止进程。
func main() {
	ctx := bootstrap.NewContext(
		context.Background(),
		&configv1.AppInfo{
			Project: _const.Project,
			AppId:   _const.AppID,
			Name:    _const.Name,
			Version: _const.Version,
		},
	)
	err := bootstrap.RunApp(ctx, NewApp)
	if err != nil {
		log.Error("服务启动失败", "error", err)
		panic(err)
	}
}
