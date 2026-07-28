package utils

import (
	"fmt"
	"testing"
)

func TestGetJSONKeys(t *testing.T) {
	var jsonStr = `
	{
		"Name": "test",
		"TableName": "test",
		"TemplateID": "test",
		"TemplateInfo": "test",
		"Limit": 0
}`
	keys, err := GetJSONKeys(jsonStr)
	if err != nil {
		t.Error("GetJSONKeys failed", err)
		return
	}
	if len(keys) != 5 {
		t.Error("GetJSONKeys failed", err)
		return
	}
	if keys[0] != "Name" {
		t.Error("GetJSONKeys failed", err)

		return
	}
	if keys[1] != "TableName" {
		t.Error("GetJSONKeys failed", err)

		return
	}
	if keys[2] != "TemplateID" {
		t.Error("GetJSONKeys failed", err)

		return
	}
	if keys[3] != "TemplateInfo" {
		t.Error("GetJSONKeys failed", err)

		return
	}
	if keys[4] != "Limit" {
		t.Error("GetJSONKeys failed", err)

		return
	}

	fmt.Println(keys)
}
