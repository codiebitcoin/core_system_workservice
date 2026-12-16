package usersys

import (
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var directoryUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)

type DirectoryIdentity struct {
	Connector string `yaml:"connector"`
	EntryUUID string `yaml:"entryUUID"`
}

func NormalizeDirectoryID(id string) string {
	if !directoryUUID.MatchString(id) {
		return ""
	}
	return strings.ToLower(id)
}

func ReadDirectoryIdentity(content []byte) (*DirectoryIdentity, error) {
	var doc struct {
		Spec struct {
			SyncedFrom *DirectoryIdentity `yaml:"syncedFrom"`
		}
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("用户目录绑定无法读取")
	}
	if source := doc.Spec.SyncedFrom; source != nil {
		source.EntryUUID = NormalizeDirectoryID(source.EntryUUID)
		if !AccountName.MatchString(source.Connector) || source.EntryUUID == "" {
			return nil, fmt.Errorf("用户目录绑定无效")
		}
	}
	return doc.Spec.SyncedFrom, nil
}
