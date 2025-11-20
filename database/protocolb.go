package database

import (
	"github.com/gotify/server/v2/model"
)

func (d *GormDatabase) CreateProtocolBMessage(pbMsg *model.ProtocolBMessage) error {
	return d.DB.Create(pbMsg).Error
}

func (d *GormDatabase) GetProtocolBMessageByBMessageID(bmsgID string) (*model.ProtocolBMessage, error) {
	pbMsg := new(model.ProtocolBMessage)
	err := d.DB.Where("b_message_id = ?", bmsgID).First(pbMsg).Error
	if err != nil {
		if err.Error() == "record not found" {
			return nil, nil
		}
		return nil, err
	}
	return pbMsg, nil
}

func (d *GormDatabase) GetProtocolBMessageByDedupeKey(userID uint, topic string, dedupeKey string) (*model.ProtocolBMessage, error) {
	if dedupeKey == "" {
		return nil, nil
	}

	pbMsg := new(model.ProtocolBMessage)
	err := d.DB.Where("user_id = ? AND topic = ? AND dedupe_key = ?", userID, topic, dedupeKey).First(pbMsg).Error
	if err != nil {
		if err.Error() == "record not found" {
			return nil, nil
		}
		return nil, err
	}
	return pbMsg, nil
}
