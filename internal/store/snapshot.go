// Package store keeps config items, version history and snapshots.
package store

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/cespare/xxhash/v2"
	"github.com/dyl-05/configc/internal/model"
)

// Snapshot is a serializable view of the config repository.
type Snapshot struct {
	Version  int                     `json:"version"`
	Configs  []*model.ConfigItem     `json:"configs"`
	Versions map[string][]*model.VersionRecord `json:"versions"`
}

// Export serializes the store to a snapshot writer.
func Export(st *ConfigStore, w io.Writer) (string, error) {
	snap := Snapshot{
		Version: 1,
		Configs: st.List(),
	}
	snap.Versions = make(map[string][]*model.VersionRecord)
	for _, item := range snap.Configs {
		snap.Versions[item.ID] = st.Versions(item.ID)
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return "", err
	}
	if _, err := w.Write(data); err != nil {
		return "", err
	}
	return fmt.Sprintf("%016x", xxhash.Sum64(data)), nil
}

// Import loads a snapshot into the store.
func Import(st *ConfigStore, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}
	st.Reset()
	for _, item := range snap.Configs {
		if err := st.Save(item); err != nil {
			return err
		}
	}
	for id, list := range snap.Versions {
		for _, rec := range list {
			if err := st.AppendVersion(rec); err != nil {
				return err
			}
		}
		_ = id
	}
	return nil
}
