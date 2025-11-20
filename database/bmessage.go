package database

import (
	"github.com/gotify/server/v2/model"
	"gorm.io/gorm"
)

func (d *GormDatabase) CreateBMessage(bmsg *model.BMessage) error {
	return d.DB.Create(bmsg).Error
}

func (d *GormDatabase) GetBMessageByID(id string) (*model.BMessage, error) {
	bmsg := new(model.BMessage)
	err := d.DB.Where("id = ?", id).First(bmsg).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return bmsg, nil
}

func (d *GormDatabase) GetBMessageByDedupeKey(userID uint, topic, dedupeKey string) (*model.BMessage, error) {
	if dedupeKey == "" {
		return nil, nil
	}

	bmsg := new(model.BMessage)
	err := d.DB.Where("user_id = ? AND topic = ? AND dedupe_key = ?", userID, topic, dedupeKey).
		Order("created_at DESC").
		First(bmsg).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return bmsg, nil
}
