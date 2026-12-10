package data

import (
	"gorm.io/gen"
	"gorm.io/gorm"
)

// TakeProjection 查询第一条投影记录，保持未找到时的错误语义。
func TakeProjection[T any](dao gen.Dao, dest *T) error {
	var rows []T
	err := dao.Limit(1).Scan(&rows)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return gorm.ErrRecordNotFound
	}
	*dest = rows[0]
	return nil
}
